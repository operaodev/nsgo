package dev.oneo.nsgo;

import android.view.View;
import android.view.ViewGroup;
import dev.oneo.nsgo.NsgoView.Group;
import java.io.DataInputStream;
import java.io.IOException;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;

/** Prints the clusters and cuts of the areas on stdin for frame_cost_test.go to hold to driver's, then checks what ShaderEffect captures. */
public final class BackdropShareCheck {
    private static void check(String msg, boolean ok) {
        if (!ok) throw new AssertionError(msg);
    }

    private static final Group surface = new Group();
    private static final List<ShaderEffect> effects = new ArrayList<>();
    private static final List<ShaderPicture> pool = new ArrayList<>();

    private static <V extends View> V place(ViewGroup parent, V v, String name, int x, int y, int w, int h) {
        v.name = name;
        v.left = x;
        v.top = y;
        v.width = w;
        v.height = h;
        if (parent != null) parent.addView(v);
        return v;
    }

    private static ShaderEffect reader(ViewGroup parent, String name, int x, int y) {
        Group host = place(parent, new Group(), name, x, y, 100, 50);
        ShaderEffect fx = new ShaderEffect(host, new ShaderNode(), () -> surface, surface);
        effects.add(fx);
        return fx;
    }

    /** Captures a frame, the readers' backdrops all due, and returns how many passes it took. */
    private static long capture() {
        for (ShaderPicture p : pool) if (p.pending) p.finish();
        for (ShaderEffect fx : effects) fx.dirty();
        return captureDue();
    }

    private static long captureDue() {
        long before = ShaderEffect.backdropCaptures;
        ShaderEffect.captureAll(effects, pool);
        return ShaderEffect.backdropCaptures - before;
    }

    public static void main(String[] args) throws IOException {
        DataInputStream in = new DataInputStream(System.in);
        for (int n = in.readInt(); n > 0; n--) {
            double scale = in.readDouble();
            int maxSide = in.readInt();
            BackdropShare.Area[] areas = new BackdropShare.Area[in.readInt()];
            for (int i = 0; i < areas.length; i++) {
                areas[i] = new BackdropShare.Area(new BackdropShare.Rect(in.readDouble(), in.readDouble(),
                        in.readDouble(), in.readDouble()), in.readInt(), in.readInt());
            }
            StringBuilder line = new StringBuilder("clusters");
            for (int[] c : BackdropShare.clusterBackdrops(areas, scale, maxSide)) {
                line.append(' ').append(Arrays.toString(c).replace(",", ""));
            }
            BackdropShare.Cut cut = BackdropShare.cutBackdrops(areas, scale, maxSide);
            line.append(" cut");
            if (cut != null) {
                line.append(' ').append(cut.pw).append(' ').append(cut.ph).append(' ')
                        .append(BackdropShare.fitsBackdropSlack(areas, cut.pw, cut.ph));
                for (int[] o : cut.offsets) line.append(' ').append(o[0]).append(' ').append(o[1]);
            }
            System.out.println(line);
        }

        place(null, surface, "surface", 0, 0, 1000, 1000);
        place(surface, new View(), "behind", 5, 6, 900, 900);
        Group wrap = place(surface, new Group(), "wrap", 10, 20, 100, 50);
        ShaderEffect a = reader(wrap, "a", 0, 0);
        View between = place(surface, new View(), "between", 115, 25, 5, 5);
        ShaderEffect b = reader(surface, "b", 120, 20);
        View front = place(surface, new View(), "front", 0, 0, 900, 900);

        // Two readers side by side share one capture, cut to each, of what is behind both.
        check("shared passes", capture() == 1 && pool.size() == 1);
        ShaderPicture shared = pool.get(0);
        check("shared size", shared.width == 210 && shared.height == 50);
        check("drawn " + shared.drawn, shared.drawn.equals(List.of("behind@-5,-14", "between@105,5")));
        check("slices", shared.slices.size() == 2 && shared.slices.get(0).offsetX == 0
                && shared.slices.get(1).offsetX == 110 && shared.slices.get(1).offsetY == 0
                && shared.slices.get(0).target == a.shader.backdrop && shared.slices.get(1).target == b.shader.backdrop);
        check("nothing due", captureDue() == 0);

        // A change while a capture is in flight waits for it, then captures once.
        b.dirty();
        a.dirty();
        check("in flight", captureDue() == 0);
        shared.finish();
        check("redrawn", a.shader.draws == 1 && b.shader.draws == 1);
        check("after it", captureDue() == 1 && pool.size() == 1);

        // A view between them over the first would show in its picture: each captures alone.
        between.left = 50;
        check("covered passes", capture() == 2);
        check("own picture", !a.shader.backdrop.target && a.shader.backdrop.drawn.equals(List.of("behind@-5,-14")));
        between.left = 115;
        check("shared again", capture() == 1 && a.shader.backdrop.target);

        // So does what a group holds past its own box.
        Group small = new Group();
        surface.removeView(front);
        surface.removeView(b.host);
        place(surface, small, "small", 300, 300, 10, 10);
        View far = place(small, new View(), "far", -270, -270, 10, 10);
        surface.addView(b.host);
        check("child past its parent", capture() == 2);
        far.visibility = View.GONE;
        check("hidden child", capture() == 1);

        // Readers that overlap, turn or scale, or lie apart capture alone.
        b.host.left = 60;
        check("overlapping", capture() == 2);
        b.host.left = 120;
        b.host.matrix.scale = 2;
        check("scaled", capture() == 2);
        b.host.matrix.scale = 1;
        b.host.left = 800;
        check("apart", capture() == 2);
        b.host.left = 120;
        check("near again", capture() == 1);
        ShaderEffect.closePool(pool);
        check("closed", pool.isEmpty());
        System.out.println("ok");
    }
}
