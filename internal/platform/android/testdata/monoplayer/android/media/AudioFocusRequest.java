package android.media;

import android.os.Handler;

public class AudioFocusRequest {
    public static class Builder {
        public Builder(int gain) {}
        public Builder setAudioAttributes(AudioAttributes a) { return this; }
        public Builder setWillPauseWhenDucked(boolean on) { return this; }
        public Builder setOnAudioFocusChangeListener(AudioManager.OnAudioFocusChangeListener l, Handler h) { return this; }
        public AudioFocusRequest build() { return new AudioFocusRequest(); }
    }
}
