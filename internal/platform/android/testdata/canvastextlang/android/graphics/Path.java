package android.graphics;

import java.awt.geom.Ellipse2D;
import java.awt.geom.Path2D;
import java.awt.geom.Rectangle2D;

public final class Path {
    public enum FillType { WINDING, EVEN_ODD }
    public enum Direction { CW, CCW }

    public Path2D.Float awt = new Path2D.Float(Path2D.WIND_NON_ZERO);
    private FillType fillType = FillType.WINDING;

    public void rewind() {
        awt = new Path2D.Float(fillType == FillType.EVEN_ODD ? Path2D.WIND_EVEN_ODD : Path2D.WIND_NON_ZERO);
    }

    public void set(Path src) {
        this.fillType = src.fillType;
        this.awt = (Path2D.Float) src.awt.clone();
    }

    public FillType getFillType() { return fillType; }

    public void setFillType(FillType ft) {
        this.fillType = ft;
        awt.setWindingRule(ft == FillType.EVEN_ODD ? Path2D.WIND_EVEN_ODD : Path2D.WIND_NON_ZERO);
    }

    public void moveTo(float x, float y) { awt.moveTo(x, y); }
    public void lineTo(float x, float y) { awt.lineTo(x, y); }
    public void quadTo(float x1, float y1, float x2, float y2) { awt.quadTo(x1, y1, x2, y2); }
    public void cubicTo(float x1, float y1, float x2, float y2, float x3, float y3) {
        awt.curveTo(x1, y1, x2, y2, x3, y3);
    }
    public void close() { awt.closePath(); }

    public void addOval(RectF oval, Direction dir) {
        awt.append(new Ellipse2D.Float(oval.left, oval.top, oval.right - oval.left, oval.bottom - oval.top), false);
    }

    public void addPath(Path src) { awt.append(src.awt, false); }
    public boolean isEmpty() { return awt.getCurrentPoint() == null; }

    public void computeBounds(RectF bounds, boolean exact) {
        Rectangle2D r = awt.getBounds2D();
        bounds.set((float) r.getMinX(), (float) r.getMinY(), (float) r.getMaxX(), (float) r.getMaxY());
    }

    public void transform(Matrix matrix, Path dst) {
        Path2D.Float next = (Path2D.Float) awt.clone();
        next.transform(matrix.toAffineTransform());
        dst.fillType = this.fillType;
        dst.awt = next;
    }
}
