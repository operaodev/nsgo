package dev.oneo.nsgo;

import android.content.Context;

/** Records what AudioPlayer reports, with the constants it names. */
class Audio {
    static final int OPENED = 1, PLAYING = 2, PAUSED = 3, PROGRESS = 4, BUFFER = 5, ENDED = 6;
    static final int PAUSE_APP = 0, PAUSE_SYSTEM = 1, INTERRUPTION_BEGAN = 0, INTERRUPTION_ENDED = 1;
    long duration, position;
    int laps;
    String failure = "";

    static void acquireCommunicationMode(Context context) {}
    static void releaseCommunicationMode(Context context) {}

    void playerPlayingChanged(int by) {}
    void reportInterruption(int owner, int kind, boolean resume) {}
    void failure(int owner, int id, String code, String message) { failure = code + ": " + message; }

    void report(int owner, int id, int phase, long duration, long position, int playback, int seeks, int laps,
            boolean buffering, String code, String message, int voices, int extra) {
        this.duration = duration;
        this.position = position;
        this.laps = laps;
    }
}
