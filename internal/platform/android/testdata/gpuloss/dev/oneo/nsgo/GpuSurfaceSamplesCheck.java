package dev.oneo.nsgo;

import android.content.Context;
import android.graphics.SurfaceTexture;
import android.opengl.EGL14;
import android.opengl.GLES30;
import android.os.Handler;
import java.io.ByteArrayOutputStream;
import java.io.DataOutputStream;
import java.io.IOException;
import java.util.ArrayList;
import java.util.List;

/**
 * Verifies that GpuView's ready event reports 4 samples only for a view that has 4x buffers it can present, that it makes them again as the view's size or the shared context changes, and that a view of 1 sample has none (#5285).
 */
public final class GpuSurfaceSamplesCheck {
    private static final String COLOR = "4x 8058 ", DEPTH = "4x 88f0 ";

    private static byte[] frame(int viewId, int gen) throws IOException {
        ByteArrayOutputStream bytes = new ByteArrayOutputStream(32);
        DataOutputStream out = new DataOutputStream(bytes);
        out.writeInt(1);
        out.writeInt(viewId);
        out.writeInt(gen);
        out.writeByte(1); // present
        out.writeInt(0); // opCount
        out.writeInt(0); // copyCount
        out.writeInt(0); // passCount
        return bytes.toByteArray();
    }

    private static void check(boolean cond, String msg) {
        if (!cond) throw new AssertionError(msg);
    }

    private static void checkBuffers(String when, String... want) {
        check(new ArrayList<>(GLES30.renderbuffers.values()).equals(List.of(want)),
                when + ": multisampled renderbuffers " + GLES30.renderbuffers.values() + ", want " + List.of(want));
    }

    /** A view's events: the samples each ready event reports, or an error's code, negative. */
    private static final class View {
        final List<Integer> events = new ArrayList<>();
        final SurfaceTexture texture = new SurfaceTexture();
        final GpuView view;
        final int id;

        View(int id, int depthFormat, int samples) {
            this.id = id;
            view = new GpuView(new Context(), 1, id, payload -> {
                if (payload[8] == GpuView.EVENT_DEVICE_READY) events.add((int) payload[payload.length - 1]);
                if (payload[8] == GpuView.EVENT_ERROR) events.add(-payload[13]);
            }, done -> {});
            view.configure(GpuView.FORMAT_RGBA8_UNORM, depthFormat, samples);
            view.onSurfaceTextureAvailable(texture, 64, 48);
            Handler.drain();
        }

        /** Presents a frame, and returns how many copies into the window that took. */
        int present(int gen) throws IOException {
            int blits = GLES30.windowBlits, swaps = EGL14.swapSuccessCount;
            check(GpuView.dispatch(1, id, frame(id, gen), true), "dispatch");
            Handler.drain();
            check(EGL14.swapSuccessCount == swaps + 1, "the frame did not swap");
            return GLES30.windowBlits - blits;
        }

        void resize(int w, int h) {
            view.onSurfaceTextureSizeChanged(texture, w, h);
            Handler.drain();
        }

        void destroy() {
            view.destroy();
            Handler.drain();
            checkBuffers("a view went");
        }
    }

    public static void main(String[] args) throws Exception {
        View one = new View(1, GpuView.FORMAT_DEPTH24_PLUS, 1);
        check(one.events.equals(List.of(1)), "a view of 1 sample reported " + one.events);
        check(one.present(1) == 0 && GLES30.storageCalls == 0, "a view of 1 sample made or presented 4x buffers");
        one.destroy();

        View four = new View(2, GpuView.FORMAT_DEPTH24_PLUS, 4);
        check(four.events.equals(List.of(4)), "a view of 4 samples reported " + four.events);
        checkBuffers("ready", COLOR + "64x48", DEPTH + "64x48");
        check(four.present(1) == 1, "a view of 4 samples did not copy them to the window");
        checkBuffers("presented", COLOR + "64x48", DEPTH + "64x48");

        // Its buffers follow its size, and the context's loss.
        four.resize(80, 60);
        four.present(1);
        checkBuffers("resized", COLOR + "80x60", DEPTH + "80x60");
        GLES30.renderbuffers.clear(); // they go with the context
        EGL14.injectNextMakeCurrentLost = true;
        GpuView.dispatch(1, 2, frame(2, 1), true);
        Handler.drain();
        check(four.events.equals(List.of(4, 4)), "reported " + four.events + " after the context's loss");
        checkBuffers("recreated", COLOR + "80x60", DEPTH + "80x60");
        check(four.present(2) == 1, "the recreated view did not copy its samples to the window");

        // A size that cannot have them is reported once, still draws, and the next size tries again.
        four.resize(5000, 60);
        check(four.present(2) == 0, "a view without its 4x buffers presented them");
        int calls = GLES30.storageCalls;
        four.present(2);
        check(GLES30.storageCalls == calls, "a size that failed was tried again");
        check(four.events.equals(List.of(4, 4, -GpuView.ERR_OUT_OF_MEMORY)), "reported " + four.events + " out of memory");
        checkBuffers("out of memory");
        four.resize(64, 48);
        check(four.present(2) == 1, "the view did not get its 4x buffers back");
        checkBuffers("back", COLOR + "64x48", DEPTH + "64x48");
        four.destroy();

        View noDepth = new View(3, GpuView.FORMAT_UNDEFINED, 4);
        checkBuffers("without depth", COLOR + "64x48");
        noDepth.destroy();

        // What cannot have or present 4 samples says 1, and draws without them.
        GLES30.maxSamples = 2;
        View few = new View(4, GpuView.FORMAT_UNDEFINED, 4);
        check(few.events.equals(List.of(1)) && few.present(1) == 0, "a device of 2 samples reported " + few.events);
        few.destroy();
        GLES30.maxSamples = 4;
        GLES30.maxRenderbufferSize = 32;
        View small = new View(5, GpuView.FORMAT_UNDEFINED, 4);
        check(small.events.equals(List.of(1)) && small.present(1) == 0, "a view out of memory reported " + small.events);
        checkBuffers("out of memory from the start");
        small.destroy();
        GLES30.maxRenderbufferSize = 4096;
        GLES30.failWindowBlits = true;
        View refused = new View(6, GpuView.FORMAT_UNDEFINED, 4);
        check(refused.events.equals(List.of(1)) && refused.present(1) == 0, "a window that refuses the copy reported " + refused.events);
        checkBuffers("refused");
        refused.destroy();
        System.out.println("GpuSurfaceSamplesCheck OK");
    }
}
