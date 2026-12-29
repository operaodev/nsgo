package android.graphics;

public class Shader {
    public enum TileMode { CLAMP, REPEAT, MIRROR }

    public Matrix localMatrix;

    public void setLocalMatrix(Matrix localM) {
        this.localMatrix = localM == null ? null : new Matrix(localM);
    }
}
