package dev.oneo.nsgo;

import android.content.Context;
import android.media.MediaExtractor;
import android.media.MediaPlayer;

import java.io.IOException;

/** Serves AudioPlayerCheck's source to the decoder. */
final class AudioSource {
    static short[] pcm;

    static boolean remote(String source) { return false; }

    static void player(Context context, MediaPlayer player, String source) throws IOException {}

    static void extractor(Context context, MediaExtractor extractor, String source) throws IOException {
        extractor.pcm = pcm;
        extractor.channels = 1;
        extractor.rate = DecodedPlayerCheck.RATE;
    }
}
