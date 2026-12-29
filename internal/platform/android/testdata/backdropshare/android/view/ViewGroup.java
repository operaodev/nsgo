package android.view;

import android.graphics.Canvas;
import java.util.ArrayList;

public class ViewGroup extends View implements ViewParent {
    public static class LayoutParams {
        public static final int MATCH_PARENT = -1;
    }

    private final ArrayList<View> children = new ArrayList<>();

    public void addView(View child) {
        child.parent = this;
        children.add(child);
    }

    public void addView(View child, LayoutParams params) { addView(child); }
    public void removeView(View child) { children.remove(child); child.parent = null; }
    public int getChildCount() { return children.size(); }
    public View getChildAt(int i) { return children.get(i); }
    public int indexOfChild(View child) { return children.indexOf(child); }

    @Override
    public void draw(Canvas canvas) {
        super.draw(canvas);
        for (View child : children) child.draw(canvas);
    }
}
