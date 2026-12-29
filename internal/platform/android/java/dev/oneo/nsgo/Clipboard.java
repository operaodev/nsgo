package dev.oneo.nsgo;

import android.content.ClipData;
import android.content.ClipDescription;
import android.content.ClipboardManager;
import android.os.PersistableBundle;
import java.io.DataInputStream;
import java.io.IOException;

/**
 * Text clipboard writes, expiring clears and EXT_CLIPBOARD wire handling.
 * Kept separate from Services so JVM unit tests can exercise failure handling
 * and expiry tracking without Android's document, camera and media classes.
 */
final class Clipboard {
    private Clipboard() {}

    interface ReplySink {
        void send(byte[] payload);
    }

    /** The text this runtime last put on the clipboard with setText and its clip's timestamp, so an expiry clears only that, and whether an expiry waits for the window's focus to check it; on the UI thread. */
    private static String clipboardText;
    private static long clipboardStamp;
    private static boolean clipboardClearPending;

    /** Forgets the last text write so an earlier expiry cannot clear a later image or failed write. */
    static void forgetText() {
        clipboardText = null;
        clipboardStamp = 0;
        clipboardClearPending = false;
    }

    /**
     * Puts text on the clipboard, with its HTML unless null, and returns "" once
     * ClipboardManager.setPrimaryClip accepts it or the failure reason when the
     * binder transaction or service refuses it. A sensitive write carries
     * ClipDescription.EXTRA_IS_SENSITIVE so copy previews and keyboard
     * suggestions hide it.
     */
    static String setText(ClipboardManager cm, String text, String html, boolean sensitive) {
        forgetText();
        if (cm == null) return "ClipboardManager is unavailable";
        ClipData clip = html == null ? ClipData.newPlainText("", text) : ClipData.newHtmlText("", text, html);
        if (sensitive) {
            PersistableBundle extras = new PersistableBundle();
            extras.putBoolean("android.content.extra.IS_SENSITIVE", true);
            clip.getDescription().setExtras(extras);
        }
        try {
            cm.setPrimaryClip(clip);
        } catch (RuntimeException e) {
            String message = e.getMessage();
            return message == null || message.isEmpty() ? e.getClass().getName() : message;
        }
        ClipDescription d = null;
        try {
            d = cm.getPrimaryClipDescription();
        } catch (RuntimeException ignored) {
            // The write already reached the clipboard; only the expiry stamp is unavailable.
        }
        clipboardText = text;
        clipboardStamp = d == null ? 0 : d.getTimestamp();
        return "";
    }

    /**
     * Empties the clipboard if it still holds the clip setText put there for text.
     * The description's timestamp tells a later copy apart without reading the clip,
     * which would show Android's paste notice. Since Android 10 an app without input
     * focus gets no description, as when the user switched to another app to paste
     * the text, so the clear waits for the window to regain focus (retryClear).
     */
    static void clearText(ClipboardManager cm, String text) {
        if (cm == null || text == null || text.isEmpty() || !text.equals(clipboardText) || clipboardStamp == 0) return;
        ClipDescription d;
        try {
            d = cm.getPrimaryClipDescription();
        } catch (RuntimeException e) {
            d = null;
        }
        if (d == null) {
            clipboardClearPending = true;
            return;
        }
        if (d.getTimestamp() == clipboardStamp) {
            try {
                cm.clearPrimaryClip();
            } catch (RuntimeException ignored) {
                // Best-effort expiry clear.
            }
        }
        forgetText();
    }

    /** Carries out an expiry clearText left waiting for the window's focus, which it has again. */
    static void retryClear(ClipboardManager cm) {
        if (clipboardClearPending) clearText(cm, clipboardText);
    }

    /** Decoded EXT_CLIPBOARD message ready to execute on the UI thread. */
    static final class Command {
        final int op;
        final int flags;
        final String text;
        final String html;
        final int surface;
        final int count;

        Command(int op, int flags, String text, String html, int surface, int count) {
            this.op = op;
            this.flags = flags;
            this.text = text;
            this.html = html;
            this.surface = surface;
            this.count = count;
        }

        void run(ClipboardManager cm, ReplySink reply) {
            if (op == Protocol.CLIPBOARD_SET) {
                String err = setText(cm, text, html, Protocol.flag(flags, 0));
                if (Protocol.flag(flags, 2) && count != 0 && reply != null) {
                    reply.send(Protocol.encodeClipboardReply(surface, count, err));
                }
            } else if (op == Protocol.CLIPBOARD_CLEAR) {
                clearText(cm, text);
            }
        }
    }

    /** Reads an EXT_CLIPBOARD body after its extended sub-kind byte. */
    static Command read(DataInputStream message) throws IOException {
        int op = message.readUnsignedByte();
        int flags = message.readUnsignedByte();
        String text = Protocol.readString(message);
        String html = Protocol.flag(flags, 1) ? Protocol.readString(message) : null;
        boolean reply = op == Protocol.CLIPBOARD_SET && Protocol.flag(flags, 2);
        int surface = reply ? message.readInt() : 0;
        int count = reply ? message.readInt() : 0;
        return new Command(op, flags, text, html, surface, count);
    }
}
