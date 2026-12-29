package android.view;

public class KeyEvent {
    public static final int ACTION_DOWN = 0;
    public static final int ACTION_UP = 1;
    public static final int KEYCODE_TAB = 61;
    public static final int KEYCODE_ENTER = 66;
    public static final int KEYCODE_DEL = 67;
    public static final int KEYCODE_F5 = 135;
    public static final int KEYCODE_F13 = 326;
    public static final int META_SHIFT_ON = 0x1;
    public static final int META_ALT_ON = 0x2;
    public static final int META_CTRL_ON = 0x1000;

    private final int action;
    private final int keyCode;
    private final int metaState;

    public KeyEvent() {
        this(ACTION_DOWN, 0, 0);
    }

    public KeyEvent(int action, int keyCode) {
        this(action, keyCode, 0);
    }

    public KeyEvent(int action, int keyCode, int metaState) {
        this.action = action;
        this.keyCode = keyCode;
        this.metaState = metaState;
    }

    public int getAction() { return action; }
    public int getKeyCode() { return keyCode; }
    public int getMetaState() { return metaState; }
    public boolean isShiftPressed() { return (metaState & META_SHIFT_ON) != 0; }
    public boolean isAltPressed() { return (metaState & META_ALT_ON) != 0; }
    public boolean isCtrlPressed() { return (metaState & META_CTRL_ON) != 0; }
    public boolean hasNoModifiers() { return !isShiftPressed() && !isAltPressed() && !isCtrlPressed(); }
    public int getUnicodeChar() { return 0; }
}
