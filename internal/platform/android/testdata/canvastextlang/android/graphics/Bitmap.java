package android.graphics;

import java.awt.image.BufferedImage;

public class Bitmap {
    public enum Config { ARGB_8888, ALPHA_8 }

    public final BufferedImage image;

    private Bitmap(int width, int height, Config config) {
        int type = config == Config.ALPHA_8 ? BufferedImage.TYPE_BYTE_GRAY : BufferedImage.TYPE_INT_ARGB;
        this.image = new BufferedImage(Math.max(width, 1), Math.max(height, 1), type);
    }

    public static Bitmap createBitmap(int width, int height, Config config) {
        return new Bitmap(width, height, config);
    }

    public int getWidth() { return image.getWidth(); }
    public int getHeight() { return image.getHeight(); }

    public void eraseColor(int color) {
        int w = image.getWidth(), h = image.getHeight();
        for (int y = 0; y < h; y++) {
            for (int x = 0; x < w; x++) {
                image.setRGB(x, y, color);
            }
        }
    }

    public int getPixel(int x, int y) { return image.getRGB(x, y); }
    public void recycle() {}
}
