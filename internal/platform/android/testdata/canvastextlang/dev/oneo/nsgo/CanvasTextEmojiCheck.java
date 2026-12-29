package dev.oneo.nsgo;

import android.graphics.Bitmap;
import android.graphics.Canvas;
import java.io.DataInputStream;
import java.io.PrintStream;
import java.util.Comparator;

/** Prints what each drawing of one text at (10, 40) draws, left to right, a line each. */
public final class CanvasTextEmojiCheck {
    public static void main(String[] args) throws Exception {
        DataInputStream in = new DataInputStream(System.in);
        PrintStream out = new PrintStream(System.out, true, "UTF-8");
        for (int n = in.readInt(); n > 0; n--) {
            byte[] ops = new byte[in.readInt()];
            in.readFully(ops);
            Canvas canvas = new Canvas(Bitmap.createBitmap(400, 60, Bitmap.Config.ARGB_8888));
            CanvasNode.play(canvas, 400, 60, ops);
            canvas.draws.sort(Comparator.comparingDouble(d -> d.x)); // an outline's is 0
            StringBuilder line = new StringBuilder();
            for (Canvas.RecordedDraw d : canvas.draws) {
                boolean outline = "path".equals(d.kind);
                if (d.sheared == outline) throw new AssertionError(d.kind + " " + d.text + " sheared: " + d.sheared);
                if (!outline && (d.x < 10 || d.x > 390)) throw new AssertionError(d.text + " drew at " + d.x);
                if (line.length() > 0) line.append('|');
                line.append(outline ? "outline" : (d.rtl ? "rtl " : "") + d.text);
            }
            out.println(line);
        }
    }
}
