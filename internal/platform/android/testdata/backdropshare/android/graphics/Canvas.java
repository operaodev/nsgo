package android.graphics;

import java.util.ArrayList;
import java.util.List;

/** Records which views draw and where their corners land. */
public class Canvas {
    public final List<String> drawn = new ArrayList<>();
    private final ArrayList<Matrix> saved = new ArrayList<>();
    private Matrix at = new Matrix();

    public int save() {
        Matrix m = new Matrix();
        m.preConcat(at);
        saved.add(m);
        return saved.size() - 1;
    }

    public int saveLayerAlpha(RectF bounds, int alpha) {
        return save();
    }

    public void restoreToCount(int count) {
        at = saved.get(count);
        while (saved.size() > count) saved.remove(saved.size() - 1);
    }

    public void translate(float x, float y) {
        Matrix m = new Matrix();
        m.x = x;
        m.y = y;
        at.preConcat(m);
    }

    public void concat(Matrix m) {
        at.preConcat(m);
    }

    public void view(String name) {
        drawn.add(name + "@" + Math.round(at.x) + "," + Math.round(at.y));
    }
}
