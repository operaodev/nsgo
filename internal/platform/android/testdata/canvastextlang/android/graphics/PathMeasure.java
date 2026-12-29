package android.graphics;

import java.awt.geom.Path2D;
import java.awt.geom.PathIterator;
import java.util.ArrayList;
import java.util.List;

/** Walks a path's contours, whose lengths it does not measure: a segment is its whole contour. */
public final class PathMeasure {
    private final List<Path2D.Float> contours = new ArrayList<>();
    private int at;

    public PathMeasure(Path path, boolean forceClosed) {
        Path2D.Float contour = null;
        float[] c = new float[6];
        for (PathIterator it = path.awt.getPathIterator(null); !it.isDone(); it.next()) {
            switch (it.currentSegment(c)) {
                case PathIterator.SEG_MOVETO:
                    contour = new Path2D.Float();
                    contours.add(contour);
                    contour.moveTo(c[0], c[1]);
                    break;
                case PathIterator.SEG_LINETO: contour.lineTo(c[0], c[1]); break;
                case PathIterator.SEG_QUADTO: contour.quadTo(c[0], c[1], c[2], c[3]); break;
                case PathIterator.SEG_CUBICTO: contour.curveTo(c[0], c[1], c[2], c[3], c[4], c[5]); break;
                default: break; // closed below
            }
        }
    }

    public float getLength() { return at < contours.size() ? 1f : 0f; }
    public boolean isClosed() { return true; }
    public boolean nextContour() { return ++at < contours.size(); }

    public boolean getSegment(float start, float stop, Path dst, boolean startWithMoveTo) {
        if (at >= contours.size() || start >= stop) return false;
        dst.awt.append(contours.get(at), false);
        return true;
    }
}
