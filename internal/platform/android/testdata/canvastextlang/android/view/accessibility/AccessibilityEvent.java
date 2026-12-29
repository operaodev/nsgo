package android.view.accessibility;

import android.view.View;

public class AccessibilityEvent {
    public static final int TYPE_VIEW_CLICKED = 1;
    public static final int TYPE_VIEW_HOVER_ENTER = 128;
    public static final int TYPE_VIEW_HOVER_EXIT = 256;
    public static final int TYPE_WINDOW_CONTENT_CHANGED = 2048;
    public static final int TYPE_VIEW_ACCESSIBILITY_FOCUSED = 32768;
    public static final int TYPE_VIEW_ACCESSIBILITY_FOCUS_CLEARED = 65536;
    public static final int CONTENT_CHANGE_TYPE_SUBTREE = 1;
    public static final int CONTENT_CHANGE_TYPE_TEXT = 2;
    public static final int CONTENT_CHANGE_TYPE_CONTENT_DESCRIPTION = 4;
    public static final int CONTENT_CHANGE_TYPE_STATE_DESCRIPTION = 64;

    public static AccessibilityEvent obtain(int eventType) { return new AccessibilityEvent(); }
    public int changeTypes;
    public void setContentChangeTypes(int changeTypes) { this.changeTypes = changeTypes; }
    public void setContentDescription(CharSequence beforeText) {}
    public void setPackageName(CharSequence packageName) {}
    public void setSource(View root, int virtualDescendantId) {}
}
