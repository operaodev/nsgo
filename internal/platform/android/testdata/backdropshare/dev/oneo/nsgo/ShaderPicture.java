package dev.oneo.nsgo;

import android.graphics.Canvas;
import java.util.ArrayList;
import java.util.List;
import java.util.function.Consumer;

/** Records captures in place of the GL thread; finish answers the one in flight. */
final class ShaderPicture {
    static final class Slice {
        final ShaderPicture target;
        final int offsetX, offsetY;
        final Runnable updated;

        Slice(ShaderPicture target, int offsetX, int offsetY, Runnable updated) {
            this.target = target;
            this.offsetX = offsetX;
            this.offsetY = offsetY;
            this.updated = updated;
        }
    }

    final int width, height;
    final boolean target;
    private final Runnable updated;
    private final List<Runnable> waiters = new ArrayList<>();
    List<String> drawn;
    List<Slice> slices;
    boolean pending, closed;

    ShaderPicture(int width, int height, Runnable updated) {
        this(width, height, updated, false);
    }

    private ShaderPicture(int width, int height, Runnable updated, boolean target) {
        this.width = width;
        this.height = height;
        this.updated = updated;
        this.target = target;
    }

    static ShaderPicture target(int width, int height) { return new ShaderPicture(width, height, null, true); }

    boolean isTargetOnly() { return target; }
    boolean isPending() { return pending; }
    boolean isClosed() { return closed; }
    void whenIdle(Runnable r) { waiters.add(r); }
    boolean take(Consumer<Canvas> draw) { return takeShared(draw, null); }

    boolean takeShared(Consumer<Canvas> draw, List<Slice> into) {
        if (pending || closed || target) return false;
        Canvas canvas = new Canvas();
        draw.accept(canvas);
        drawn = canvas.drawn;
        slices = into;
        pending = true;
        return true;
    }

    void finish() {
        pending = false;
        if (slices != null) for (Slice s : slices) s.updated.run();
        else updated.run();
        List<Runnable> run = new ArrayList<>(waiters);
        waiters.clear();
        for (Runnable r : run) r.run();
    }

    void close() { closed = true; }
}
