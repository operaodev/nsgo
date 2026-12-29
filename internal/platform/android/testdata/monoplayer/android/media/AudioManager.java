package android.media;

public class AudioManager {
    public static final String ACTION_AUDIO_BECOMING_NOISY = "noisy";
    public static final int AUDIOFOCUS_GAIN = 1, AUDIOFOCUS_GAIN_TRANSIENT = 2, AUDIOFOCUS_REQUEST_GRANTED = 1;
    public static final int AUDIOFOCUS_LOSS = -1, AUDIOFOCUS_LOSS_TRANSIENT = -2, AUDIOFOCUS_LOSS_TRANSIENT_CAN_DUCK = -3;

    public interface OnAudioFocusChangeListener {
        void onAudioFocusChange(int change);
    }

    public int requestAudioFocus(AudioFocusRequest r) { return AUDIOFOCUS_REQUEST_GRANTED; }
    public int abandonAudioFocusRequest(AudioFocusRequest r) { return AUDIOFOCUS_REQUEST_GRANTED; }
}
