package dev.oneo.nsgo;

import java.util.ArrayList;
import java.util.List;

/**
 * Portable backdrop clustering and cutting geometry matching
 * internal/driver/backdropshare.go, free of Android classes so JVM tests verify
 * parity directly against driver.ClusterBackdrops and driver.CutBackdrops.
 */
final class BackdropShare {
    static final double SHARE_SLACK = 2.0;
    static final int MAX_PICTURE_SIDE = 4096;

    private BackdropShare() {}

    /** Axis-aligned rectangle in a surface root's coordinate space. */
    static final class Rect {
        final double x, y, w, h;

        Rect(double x, double y, double w, double h) {
            this.x = x;
            this.y = y;
            this.w = w;
            this.h = h;
        }

        boolean finite() {
            return Double.isFinite(x) && Double.isFinite(y) && Double.isFinite(w) && Double.isFinite(h);
        }

        Rect union(Rect o) {
            double x0 = Math.min(x, o.x);
            double y0 = Math.min(y, o.y);
            double x1 = Math.max(x + w, o.x + o.w);
            double y1 = Math.max(y + h, o.y + o.h);
            return new Rect(x0, y0, x1 - x0, y1 - y0);
        }

        Rect intersection(Rect o) {
            double x0 = Math.max(x, o.x);
            double y0 = Math.max(y, o.y);
            double x1 = Math.min(x + w, o.x + o.w);
            double y1 = Math.min(y + h, o.y + o.h);
            if (x1 <= x0 || y1 <= y0) return null;
            return new Rect(x0, y0, x1 - x0, y1 - y0);
        }

        boolean meets(Rect o) {
            return Math.min(x + w, o.x + o.w) > Math.max(x, o.x)
                    && Math.min(y + h, o.y + o.h) > Math.max(y, o.y);
        }

        Rect grow(double by) {
            return new Rect(x - by, y - by, w + 2 * by, h + 2 * by);
        }
    }

    /** Pairs a backdrop reader's rectangle in root space with its picture pixel dimensions. */
    static final class Area {
        final Rect rect;
        final int pw, ph;

        Area(Rect rect, int pw, int ph) {
            this.rect = rect;
            this.pw = pw;
            this.ph = ph;
        }
    }

    /** The shared union picture's bounds, pixel size and each member's pixel origin inside it. */
    static final class Cut {
        final Rect union;
        final int[][] offsets;
        final int pw, ph;

        Cut(Rect union, int[][] offsets, int pw, int ph) {
            this.union = union;
            this.offsets = offsets;
            this.pw = pw;
            this.ph = ph;
        }
    }

    private static boolean wholePixel(double v) {
        return Math.abs(v - Math.rint(v)) < 1e-3;
    }

    private static int roundPixel(double v) {
        return (int) Math.rint(v);
    }

    /**
     * Computes the union rectangle, per-member pixel offsets and total pixel
     * size for areas at scale, or null when unaligned or over maxSide.
     */
    static Cut cutBackdrops(Area[] areas, double scale, int maxSide) {
        if (areas == null || areas.length == 0 || scale <= 0) return null;
        Rect union = areas[0].rect;
        if (union == null || !union.finite()) return null;
        for (int i = 1; i < areas.length; i++) {
            Rect r = areas[i].rect;
            if (r == null || !r.finite()) return null;
            union = union.union(r);
        }
        int[][] offsets = new int[areas.length][2];
        int totalW = 0, totalH = 0;
        for (int i = 0; i < areas.length; i++) {
            Area a = areas[i];
            if (a.pw <= 0 || a.ph <= 0) return null;
            double dx = (a.rect.x - union.x) * scale;
            double dy = (a.rect.y - union.y) * scale;
            if (!wholePixel(dx) || !wholePixel(dy) || dx < -1e-3 || dy < -1e-3) return null;
            int ox = roundPixel(dx);
            int oy = roundPixel(dy);
            offsets[i][0] = ox;
            offsets[i][1] = oy;
            totalW = Math.max(totalW, ox + a.pw);
            totalH = Math.max(totalH, oy + a.ph);
        }
        if (totalW <= 0 || totalH <= 0) return null;
        if (maxSide > 0 && (totalW > maxSide || totalH > maxSide)) return null;
        return new Cut(union, offsets, totalW, totalH);
    }

    /** Reports whether a shared picture of pw by ph pixels stays within 2x the sum of areas' pixel areas. */
    static boolean fitsBackdropSlack(Area[] areas, int pw, int ph) {
        double own = 0;
        for (Area a : areas) own += (double) a.pw * (double) a.ph;
        return own > 0 && (double) pw * (double) ph <= SHARE_SLACK * own;
    }

    private static final class ClusterSet {
        final ArrayList<Integer> members = new ArrayList<>();
        double x, y;
        int w, h;
        double own;

        ClusterSet(int first, double x, double y, int w, int h, double own) {
            members.add(first);
            this.x = x;
            this.y = y;
            this.w = w;
            this.h = h;
            this.own = own;
        }
    }

    /**
     * Greedily groups backdrop reader areas into clusters of 2 or more readers
     * whose union aligns on whole pixels, fits within maxSide, and stays within
     * SHARE_SLACK (2x) the sum of its members' pixel areas.
     */
    static int[][] clusterBackdrops(Area[] areas, double scale, int maxSide) {
        if (areas == null || areas.length < 2 || scale <= 0) return new int[0][];
        List<ClusterSet> sets = new ArrayList<>();
        for (int i = 0; i < areas.length; i++) {
            Area a = areas[i];
            if (a == null || a.pw <= 0 || a.ph <= 0 || a.rect == null || !a.rect.finite()) continue;
            double px = (double) a.pw * (double) a.ph;
            boolean joined = false;
            for (int s = 0; s < sets.size(); s++) {
                ClusterSet set = sets.get(s);
                double dx = (a.rect.x - set.x) * scale;
                double dy = (a.rect.y - set.y) * scale;
                if (!wholePixel(dx) || !wholePixel(dy)) continue;
                double nx;
                int nw;
                if (dx < 0) {
                    nx = a.rect.x;
                    nw = Math.max(set.w + roundPixel(-dx), a.pw);
                } else {
                    nx = set.x;
                    nw = Math.max(set.w, roundPixel(dx) + a.pw);
                }
                double ny;
                int nh;
                if (dy < 0) {
                    ny = a.rect.y;
                    nh = Math.max(set.h + roundPixel(-dy), a.ph);
                } else {
                    ny = set.y;
                    nh = Math.max(set.h, roundPixel(dy) + a.ph);
                }
                if (maxSide > 0 && (nw > maxSide || nh > maxSide)) continue;
                double nown = set.own + px;
                if ((double) nw * (double) nh > SHARE_SLACK * nown) continue;
                set.x = nx;
                set.y = ny;
                set.w = nw;
                set.h = nh;
                set.own = nown;
                set.members.add(i);
                joined = true;
                break;
            }
            if (!joined) {
                sets.add(new ClusterSet(i, a.rect.x, a.rect.y, a.pw, a.ph, px));
            }
        }
        List<int[]> out = new ArrayList<>();
        for (ClusterSet set : sets) {
            if (set.members.size() > 1) {
                int[] arr = new int[set.members.size()];
                for (int i = 0; i < arr.length; i++) arr[i] = set.members.get(i);
                out.add(arr);
            }
        }
        return out.toArray(new int[0][]);
    }
}
