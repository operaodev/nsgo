package android.media;

import java.util.ArrayList;
import java.util.List;

/** Stands still at the position the check gives it and records its seeks, in milliseconds as the real one takes them. */
public class MediaPlayer {
    public static final int SEEK_CLOSEST = 3, MEDIA_INFO_BUFFERING_START = 701, MEDIA_INFO_BUFFERING_END = 702;
    public static final int MEDIA_ERROR_SERVER_DIED = 100, MEDIA_ERROR_IO = -1004, MEDIA_ERROR_MALFORMED = -1007;
    public static final int MEDIA_ERROR_UNSUPPORTED = -1010, MEDIA_ERROR_TIMED_OUT = -110;
    public static MediaPlayer last;

    public interface OnPreparedListener { void onPrepared(MediaPlayer p); }
    public interface OnCompletionListener { void onCompletion(MediaPlayer p); }
    public interface OnSeekCompleteListener { void onSeekComplete(MediaPlayer p); }
    public interface OnInfoListener { boolean onInfo(MediaPlayer p, int what, int extra); }
    public interface OnErrorListener { boolean onError(MediaPlayer p, int what, int extra); }

    public static class TrackInfo {
        public static final int MEDIA_TRACK_TYPE_AUDIO = 2;
        public int getTrackType() { return MEDIA_TRACK_TYPE_AUDIO; }
    }

    public final List<Long> seeks = new ArrayList<>();
    public OnPreparedListener prepared;
    public OnCompletionListener completion;
    public OnSeekCompleteListener sought;
    public int position, duration = 1000;
    private boolean playing;

    public MediaPlayer() { last = this; }

    public void setAudioAttributes(AudioAttributes a) {}
    public boolean setPreferredDevice(AudioDeviceInfo d) { return true; }
    public void setOnPreparedListener(OnPreparedListener l) { prepared = l; }
    public void setOnCompletionListener(OnCompletionListener l) { completion = l; }
    public void setOnSeekCompleteListener(OnSeekCompleteListener l) { sought = l; }
    public void setOnInfoListener(OnInfoListener l) {}
    public void setOnErrorListener(OnErrorListener l) {}
    public void prepareAsync() {}
    public TrackInfo[] getTrackInfo() { return new TrackInfo[] {new TrackInfo()}; }
    public int getDuration() { return duration; }
    public int getCurrentPosition() { return position; }
    public boolean isPlaying() { return playing; }
    public void start() { playing = true; }
    public void pause() { playing = false; }
    public void setVolume(float left, float right) {}
    public PlaybackParams getPlaybackParams() { return new PlaybackParams(); }
    public void setPlaybackParams(PlaybackParams p) {}
    public void release() {}

    public void seekTo(long ms, int mode) {
        seeks.add(ms);
        position = (int) ms;
    }
}
