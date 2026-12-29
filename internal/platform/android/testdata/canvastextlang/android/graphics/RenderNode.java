package android.graphics;

public final class RenderNode {
    public RenderNode(String name) {}
    public boolean setPosition(int left, int top, int right, int bottom) { return true; }
    public boolean setUseCompositingLayer(boolean forceToLayer, Paint paint) { return true; }
    public RecordingCanvas beginRecording(int width, int height) { return new RecordingCanvas(); }
    public void endRecording() {}
    public void discardDisplayList() {}
}
