package android.view;

import android.content.Context;
import android.content.res.Resources;
import android.graphics.Canvas;
import android.os.Bundle;
import android.view.accessibility.AccessibilityEvent;
import android.view.accessibility.AccessibilityNodeInfo;
import android.view.accessibility.AccessibilityNodeProvider;

public class View {
    public static final int NO_ID = -1;
    public static final int IMPORTANT_FOR_ACCESSIBILITY_AUTO = 0;
    public static final int IMPORTANT_FOR_ACCESSIBILITY_YES = 1;
    public static final int IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS = 4;
    public static final int VISIBLE = 0;
    public static final int GONE = 8;
    public static final int ACCESSIBILITY_LIVE_REGION_POLITE = 1;
    public static final int ACCESSIBILITY_LIVE_REGION_ASSERTIVE = 2;

    private final Context context;
    public ViewParent parent;
    public int width, height;

    public View(Context context) {
        this.context = context != null ? context : new Context();
    }

    public Context getContext() { return context; }
    public Resources getResources() { return context.getResources(); }
    public int getWidth() { return width; }
    public int getHeight() { return height; }
    public ViewParent getParent() { return parent; }
    public void invalidate() {}
    public int importance, visibility = VISIBLE;
    public void setImportantForAccessibility(int mode) { importance = mode; }
    public int getImportantForAccessibility() { return importance; }
    public int getVisibility() { return visibility; }
    public boolean removeCallbacks(Runnable action) { return true; }
    public boolean postDelayed(Runnable action, long delayMillis) { return true; }
    public void sendAccessibilityEventUnchecked(AccessibilityEvent event) {}
    public void getLocationOnScreen(int[] outLocation) { outLocation[0] = 0; outLocation[1] = 0; }
    public boolean dispatchTouchEvent(MotionEvent event) { return false; }
    public boolean dispatchHoverEvent(MotionEvent event) { return false; }
    public AccessibilityNodeProvider getAccessibilityNodeProvider() { return null; }
    public void onInitializeAccessibilityNodeInfo(AccessibilityNodeInfo info) {}
    public boolean performAccessibilityAction(int action, Bundle arguments) { return false; }
    protected void onSizeChanged(int w, int h, int oldw, int oldh) {}
    protected void onDetachedFromWindow() {}
    protected void onDraw(Canvas canvas) {}
}
