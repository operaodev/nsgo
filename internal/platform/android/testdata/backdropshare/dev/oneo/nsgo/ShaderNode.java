package dev.oneo.nsgo;

import android.view.View;

final class ShaderNode extends View {
    static final int FILL = 0, EFFECT = 1, TRANSITION = 2, SCREEN = 3, SCREEN_TRANSITION = 4, NAV = 5;
    static final int CONTENT = 0, BACKDROP = 1, FROM = 2, TO = 3;
    int role = EFFECT, reads = 1 << BACKDROP, margin, draws;
    boolean running, backwards;
    Runnable pictureShown;
    ShaderPicture backdrop;

    boolean available() { return true; }
    void resetEffectFrame() {}
    void draw() { draws++; }
    void inputs(ShaderPicture[] inputs, int required) { backdrop = inputs == null ? null : inputs[BACKDROP]; }
}
