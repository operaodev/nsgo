package android.graphics;

public final class RectF {
    public float left, top, right, bottom;

    public RectF() {}
    public RectF(float l, float t, float r, float b) { set(l, t, r, b); }

    public void set(float l, float t, float r, float b) { left = l; top = t; right = r; bottom = b; }
    public void inset(float dx, float dy) { set(left + dx, top + dy, right - dx, bottom - dy); }
    public boolean contains(RectF r) { return left <= r.left && top <= r.top && right >= r.right && bottom >= r.bottom; }
    public void set(RectF src) { set(src.left, src.top, src.right, src.bottom); }
}
