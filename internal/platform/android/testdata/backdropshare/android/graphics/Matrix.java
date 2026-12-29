package android.graphics;

/** Scales and translations, all the check places views with. */
public class Matrix {
    public static final int MSCALE_X = 0, MSKEW_X = 1, MTRANS_X = 2, MSKEW_Y = 3, MSCALE_Y = 4, MTRANS_Y = 5,
            MPERSP_0 = 6, MPERSP_1 = 7, MPERSP_2 = 8;
    public float scale = 1, x, y;

    public boolean isIdentity() {
        return scale == 1 && x == 0 && y == 0;
    }

    public void getValues(float[] v) {
        v[0] = scale; v[1] = 0; v[2] = x; v[3] = 0; v[4] = scale; v[5] = y; v[6] = 0; v[7] = 0; v[8] = 1;
    }

    public void reset() {
        scale = 1;
        x = y = 0;
    }

    public boolean invert(Matrix out) {
        out.scale = 1 / scale;
        out.x = -x / scale;
        out.y = -y / scale;
        return true;
    }

    /** this = this * m. */
    public void preConcat(Matrix m) {
        x += scale * m.x;
        y += scale * m.y;
        scale *= m.scale;
    }
}
