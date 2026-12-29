package dev.oneo.nsgo;

import android.view.View;

final class BackdropWatch {
    private boolean stale = true;

    BackdropWatch(View target, View observer) {}

    void ensureStarted(View target) {}
    void stop() {}
    void invalidate() { stale = true; }
    boolean isStale() { return stale; }
    boolean due(int width, int height, int margin) { return stale; }
    void taken(int width, int height, int margin) { stale = false; }
}
