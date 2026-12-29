package android.graphics;

public class Color {
    public static final int TRANSPARENT = 0x00000000;
    public static final int BLACK = 0xff000000;
    public static final int WHITE = 0xffffffff;

    public static int alpha(int color) { return color >>> 24; }
    public static int red(int color) { return (color >> 16) & 0xff; }
    public static int green(int color) { return (color >> 8) & 0xff; }
    public static int blue(int color) { return color & 0xff; }
    public static long pack(int color) { return color & 0xffffffffL; }
}
