package android

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/testhost"
)

func TestClipboardWriteResultEnvironmentCapability(t *testing.T) {
	testhost.RequireSource(t)
	javaBytes, err := os.ReadFile(filepath.Join("java", "dev", "oneo", "nsgo", "Protocol.java"))
	if err != nil {
		t.Fatal(err)
	}
	if m := regexp.MustCompile(`static final int CAP_CLIPBOARD_WRITE_RESULT = (\d+);`).FindStringSubmatch(string(javaBytes)); m == nil || m[1] != strconv.Itoa(capClipboardWriteResult) {
		t.Fatalf("Protocol.java CAP_CLIPBOARD_WRITE_RESULT = %v, want %d", m, capClipboardWriteResult)
	}
	viewBytes, err := os.ReadFile(filepath.Join("java", "dev", "oneo", "nsgo", "NsgoView.java"))
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`Protocol\.writeString\(d, first\.shortDatePattern\(formatLocale\)\);\s*(?://[^\n]*\n\s*)*d\.writeByte\([^;]*Protocol\.CAP_CLIPBOARD_WRITE_RESULT`).Match(viewBytes) {
		t.Fatal("NsgoView.java must write Protocol.CAP_CLIPBOARD_WRITE_RESULT after shortDatePattern")
	}

	buildPacket := func(third byte, withEighth bool, eighth byte) []byte {
		var w writer
		writeBaseEnvironment(&w, "en-US")
		w.byte(1)
		w.str("h23")
		w.str("metric")
		w.str("celsius")
		w.str("US")
		w.byte(third)
		w.byte(0)
		w.str("")
		w.byte(0)
		w.byte(0)
		w.byte(0)
		w.byte(0)
		w.byte(0)
		w.byte(0)
		w.byte(capFolderWrite)
		w.byte(dynamicColorsNone)
		w.str("yyyy-MM-dd")
		if withEighth {
			w.byte(eighth)
		}
		return w.buf
	}

	for _, tc := range []struct {
		name       string
		third      byte
		withEighth bool
		eighth     byte
		want       bool
	}{
		{"older runtime without eighth byte", capExtendedMessages, false, 0, false},
		{"eighth byte clear", capExtendedMessages, true, 0, false},
		{"capability without extended messages", 0, true, capClipboardWriteResult, false},
		{"capable runtime", capExtendedMessages, true, capClipboardWriteResult, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := reader{buf: buildPacket(tc.third, tc.withEighth, tc.eighth)}
			env := readEnvironment(&r)
			if env.ClipboardWriteResult != tc.want {
				t.Fatalf("ClipboardWriteResult = %v, want %v", env.ClipboardWriteResult, tc.want)
			}
			if len(r.buf) != 0 {
				t.Fatalf("readEnvironment left %d trailing bytes", len(r.buf))
			}
		})
	}
}

func TestAndroidClipboardWriteJava(t *testing.T) {
	javac, java := androidJDK(t)
	stubs := t.TempDir()
	classes := t.TempDir()

	writeStub := func(rel, src string) string {
		p := filepath.Join(stubs, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}

	files := []string{
		filepath.Join("java", "dev", "oneo", "nsgo", "Protocol.java"),
		filepath.Join("java", "dev", "oneo", "nsgo", "Clipboard.java"),
		writeStub("android/os/PersistableBundle.java", `package android.os;
import java.util.HashMap;
import java.util.Map;
public final class PersistableBundle {
    private final Map<String, Boolean> bools = new HashMap<>();
    public void putBoolean(String key, boolean value) { bools.put(key, value); }
    public boolean getBoolean(String key) { return Boolean.TRUE.equals(bools.get(key)); }
}
`),
		writeStub("android/content/ClipDescription.java", `package android.content;
import android.os.PersistableBundle;
public final class ClipDescription {
    private final long stamp;
    private PersistableBundle extras;
    public ClipDescription(long stamp) { this.stamp = stamp; }
    public void setExtras(PersistableBundle extras) { this.extras = extras; }
    public PersistableBundle getExtras() { return extras; }
    public long getTimestamp() { return stamp; }
}
`),
		writeStub("android/content/ClipData.java", `package android.content;
public final class ClipData {
    public final String text;
    public final String html;
    private final ClipDescription description;
    private static long nextStamp = 100;
    private ClipData(String text, String html) {
        this.text = text;
        this.html = html;
        this.description = new ClipDescription(++nextStamp);
    }
    public static ClipData newPlainText(CharSequence label, CharSequence text) {
        return new ClipData(String.valueOf(text), null);
    }
    public static ClipData newHtmlText(CharSequence label, CharSequence text, String html) {
        return new ClipData(String.valueOf(text), html);
    }
    public ClipDescription getDescription() { return description; }
}
`),
		writeStub("android/content/ClipboardManager.java", `package android.content;
public final class ClipboardManager {
    public ClipData primary;
    public RuntimeException writeFailure;
    public RuntimeException descFailure;
    public boolean unfocused;
    public int clearCalls;
    public void setPrimaryClip(ClipData clip) {
        if (writeFailure != null) throw writeFailure;
        primary = clip;
    }
    public ClipDescription getPrimaryClipDescription() {
        if (descFailure != null) throw descFailure;
        if (unfocused || primary == null) return null;
        return primary.getDescription();
    }
    public void clearPrimaryClip() {
        clearCalls++;
        primary = null;
    }
}
`),
		writeStub("dev/oneo/nsgo/ClipboardWriteCheck.java", `package dev.oneo.nsgo;
import android.content.ClipboardManager;
import android.os.PersistableBundle;
import java.io.ByteArrayInputStream;
import java.io.DataInputStream;
import java.io.DataOutputStream;
import java.util.ArrayList;
import java.util.List;
public final class ClipboardWriteCheck {
    private static void check(boolean cond, String why) {
        if (!cond) throw new AssertionError(why);
    }
    public static void main(String[] args) throws Exception {
        DataInputStream in = new DataInputStream(System.in);
        DataOutputStream out = new DataOutputStream(System.out);
        ClipboardManager cm = new ClipboardManager();
        List<byte[]> replies = new ArrayList<>();

        // 1. HTML + sensitive write with Count != 0 succeeds and emits one CLIPBOARD_REPLY.
        byte[] msg1 = new byte[in.readInt()];
        in.readFully(msg1);
        Clipboard.read(new DataInputStream(new ByteArrayInputStream(msg1))).run(cm, replies::add);
        check(cm.primary != null && "s3cret".equals(cm.primary.text) && "<b>s3cret</b>".equals(cm.primary.html),
                "clip1 contents mismatch");
        PersistableBundle extras = cm.primary.getDescription().getExtras();
        check(extras != null && extras.getBoolean("android.content.extra.IS_SENSITIVE"), "missing sensitive mark");
        check(replies.size() == 1, "expected 1 reply after msg1");

        // 2. Fire-and-forget write without reply flag emits no reply.
        byte[] msg2 = new byte[in.readInt()];
        in.readFully(msg2);
        Clipboard.read(new DataInputStream(new ByteArrayInputStream(msg2))).run(cm, replies::add);
        check("plain".equals(cm.primary.text) && cm.primary.html == null, "clip2 contents mismatch");
        check(replies.size() == 1, "fire-and-forget write emitted a reply");

        // 3. Binder TransactionTooLargeException failure is caught, leaves prior clip alone,
        //    forgets the app's last write so clearText cannot wipe the prior clip, and emits error reply.
        cm.writeFailure = new RuntimeException("android.os.TransactionTooLargeException: data parcel size 1572864 bytes");
        byte[] msg3 = new byte[in.readInt()];
        in.readFully(msg3);
        Clipboard.read(new DataInputStream(new ByteArrayInputStream(msg3))).run(cm, replies::add);
        check("plain".equals(cm.primary.text), "failed write altered primary clip");
        Clipboard.clearText(cm, "plain");
        Clipboard.clearText(cm, "oversized");
        check(cm.clearCalls == 0 && "plain".equals(cm.primary.text), "expiry after failed write cleared prior clip");
        check(replies.size() == 2, "expected error reply after msg3");

        // 4. Null ClipboardManager fails cleanly instead of claiming written.
        byte[] msg4 = new byte[in.readInt()];
        in.readFully(msg4);
        Clipboard.read(new DataInputStream(new ByteArrayInputStream(msg4))).run(null, replies::add);
        check(replies.size() == 3, "expected error reply for null ClipboardManager");

        // 5. SecurityException only on getPrimaryClipDescription() after setPrimaryClip succeeded still reports written.
        cm.writeFailure = null;
        cm.descFailure = new SecurityException("no focus for clip description");
        byte[] msg5 = new byte[in.readInt()];
        in.readFully(msg5);
        Clipboard.read(new DataInputStream(new ByteArrayInputStream(msg5))).run(cm, replies::add);
        check("unfocused-ok".equals(cm.primary.text) && replies.size() == 4, "descFailure broke successful write");

        out.writeInt(replies.size());
        for (byte[] r : replies) {
            out.writeInt(r.length);
            out.write(r);
        }
        out.flush();
    }
}
`),
	}

	compileArgs := append([]string{"-encoding", "UTF-8", "-d", classes}, files...)
	if out, err := exec.CommandContext(t.Context(), javac, compileArgs...).CombinedOutput(); err != nil {
		t.Fatalf("javac: %v\n%s", err, out)
	}

	var stdin writer
	appendCmd := func(op byte, text, html string, sensitive bool, surface, count uint32) {
		var body writer
		writeClipboardWithReply(&body, op, text, html, sensitive, surface, count)
		stdin.u32(uint32(len(body.buf)))
		stdin.buf = append(stdin.buf, body.buf...)
	}
	appendCmd(clipboardSet, "s3cret", "<b>s3cret</b>", true, 0, 11)
	appendCmd(clipboardSet, "plain", "", false, 0, 0)
	appendCmd(clipboardSet, "oversized", "", false, 4, 22)
	appendCmd(clipboardSet, "no-manager", "", false, 0, 33)
	appendCmd(clipboardSet, "unfocused-ok", "", false, 2, 44)

	cmd := exec.CommandContext(t.Context(), java, "-cp", classes, "dev.oneo.nsgo.ClipboardWriteCheck")
	cmd.Stdin = strings.NewReader(string(stdin.buf))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("ClipboardWriteCheck: %v\n%s", err, out)
	}

	r := reader{buf: out}
	n := r.u32()
	if n != 4 {
		t.Fatalf("got %d replies, want 4", n)
	}
	decodeNext := func() (uint32, driver.Event) {
		t.Helper()
		frame := r.bytes()
		fr := reader{buf: frame}
		surf, ev := readClipboardReply(&fr)
		if len(fr.buf) != 0 {
			t.Fatalf("readClipboardReply left %d trailing bytes", len(fr.buf))
		}
		return surf, ev
	}

	surf, ev := decodeNext()
	if surf != 0 || ev.Kind != driver.EventClipboard || ev.Count != 11 || ev.Data.(driver.ClipboardResult).Err != nil {
		t.Fatalf("reply 1 = surf %d ev %+v, want written for count 11", surf, ev)
	}
	surf, ev = decodeNext()
	if surf != 4 || ev.Count != 22 {
		t.Fatalf("reply 2 = surf %d ev %+v, want surf 4 count 22", surf, ev)
	}
	if cerr := ev.Data.(driver.ClipboardResult).Err; cerr == nil || !strings.Contains(cerr.Error(), "TransactionTooLargeException") {
		t.Fatalf("reply 2 err = %v, want TransactionTooLargeException", cerr)
	}
	surf, ev = decodeNext()
	if surf != 0 || ev.Count != 33 || ev.Data.(driver.ClipboardResult).Err == nil {
		t.Fatalf("reply 3 = surf %d ev %+v, want failure for null ClipboardManager", surf, ev)
	}
	surf, ev = decodeNext()
	if surf != 2 || ev.Count != 44 || ev.Data.(driver.ClipboardResult).Err != nil {
		t.Fatalf("reply 4 = surf %d ev %+v, want written despite description SecurityException", surf, ev)
	}
	if len(r.buf) != 0 {
		t.Fatalf("trailing stdout bytes: %d", len(r.buf))
	}
}
