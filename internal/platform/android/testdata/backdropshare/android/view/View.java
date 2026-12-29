package android.view;

import android.graphics.Canvas;
import android.graphics.Matrix;
import android.graphics.drawable.Drawable;

public class View {
    public static final int VISIBLE = 0, GONE = 8;
    public String name = "";
    public ViewGroup parent;
    public int left, top, width, height, visibility = VISIBLE;
    public float alpha = 1, z;
    public final Matrix matrix = new Matrix();

    public ViewParent getParent() { return parent; }
    public int getLeft() { return left; }
    public int getTop() { return top; }
    public int getWidth() { return width; }
    public int getHeight() { return height; }
    public int getVisibility() { return visibility; }
    public float getAlpha() { return alpha; }
    public float getZ() { return z; }
    public int getScrollX() { return 0; }
    public int getScrollY() { return 0; }
    public Matrix getMatrix() { return matrix; }
    public Drawable getBackground() { return null; }
    public boolean isAttachedToWindow() { return true; }
    public boolean isHardwareAccelerated() { return true; }
    public void invalidate() {}
    public void postInvalidateOnAnimation() {}
    public void setLayoutParams(ViewGroup.LayoutParams params) {}

    public void draw(Canvas canvas) {
        canvas.view(name);
    }

    public void transformMatrixToGlobal(Matrix out) {
        if (parent != null) parent.transformMatrixToGlobal(out);
        Matrix m = new Matrix();
        m.x = left;
        m.y = top;
        out.preConcat(m);
        out.preConcat(matrix);
    }
}
