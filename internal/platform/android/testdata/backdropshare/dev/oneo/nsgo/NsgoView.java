package dev.oneo.nsgo;

import android.graphics.Canvas;
import android.view.View;
import android.widget.FrameLayout;

final class NsgoView {
    static final class Group extends FrameLayout {
        ShaderEffect effect;

        void picture(Canvas canvas, boolean previous) {}
    }

    static void detach(View view) {
        if (view.parent != null) view.parent.removeView(view);
    }
}
