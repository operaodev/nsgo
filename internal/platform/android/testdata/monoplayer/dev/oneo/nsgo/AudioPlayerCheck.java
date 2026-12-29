package dev.oneo.nsgo;

import android.content.Context;
import android.media.AudioTrack;
import android.media.MediaPlayer;
import android.os.Handler;

import java.util.List;
import java.util.concurrent.TimeUnit;

/** Runs AudioPlayer on both its engines and checks where seeks and loops land, in microseconds. */
public final class AudioPlayerCheck {
    static AudioPlayer open(Audio audio, Handler media, boolean loop, long loopStart, long loopEnd, long position, boolean mono) {
        AudioPlayer p = new AudioPlayer(audio, new Context(), media, 1, 2, "source", 1, 1, loop, loopStart, loopEnd, 0, 100, position, mono);
        p.play(true);
        return p;
    }

    static void eq(long got, long want, String what) {
        DecodedPlayerCheck.check(got == want, what + " " + got + ", want " + want);
    }

    /** MediaPlayer takes milliseconds: every position reaches it rounded to the nearest. */
    static void mediaPlayer() {
        Audio audio = new Audio();
        Handler media = new Handler();
        AudioPlayer p = open(audio, media, true, 101999, 500400, 1999, false);
        MediaPlayer player = MediaPlayer.last;
        player.prepared.onPrepared(player);
        eq(audio.duration, 1000000, "duration");
        eq(player.seeks.get(0), 2, "the opening position 1999 us");
        player.sought.onSeekComplete(player);
        eq(audio.position, 2000, "the position reported");
        for (long[] c : new long[][] {{2499, 2}, {2500, 3}, {498600, 499}}) {
            p.seek(c[0]);
            eq(player.seeks.get(player.seeks.size() - 1), c[1], "a seek to " + c[0] + " us");
            player.sought.onSeekComplete(player);
        }

        // 1.4 ms before the loop end, the check is due once the end is reached and never loops before it.
        eq(loopEndDelay(media), 2, "the wait for the loop end");
        int seeks = player.seeks.size();
        player.position = 500;
        runLoopEnd(media);
        eq(player.seeks.size(), seeks, "seeks before the loop end");
        player.position = 501;
        runLoopEnd(media);
        eq(player.seeks.size(), seeks + 1, "seeks at the loop end");
        eq(player.seeks.get(seeks), 102, "the loop start 101999 us");
        eq(audio.laps, 1, "laps");
        player.sought.onSeekComplete(player);

        // The track's end loops to the same place.
        player.completion.onCompletion(player);
        eq(player.seeks.get(seeks + 1), 102, "the loop start after the track's end");
        p.close();
        DecodedPlayerCheck.check(audio.failure.isEmpty(), audio.failure);
    }

    /** The loop end's callback is the one delayed for neither the progress interval (100 ms) nor the load timeout. */
    static Runnable loopEnd(Handler media) {
        for (Runnable r : media.delayed.keySet()) if (media.delayed.get(r) < 100) return r;
        throw new AssertionError("no loop end is due: " + media.delayed.values());
    }

    static long loopEndDelay(Handler media) { return media.delayed.get(loopEnd(media)); }

    static void runLoopEnd(Handler media) {
        Runnable r = loopEnd(media);
        media.delayed.remove(r);
        r.run();
    }

    /** DecodedPlayer starts a loop over at the output frame nearest its LoopStart. */
    static void decodedPlayer(long loopStart) throws Exception {
        short[] pcm = new short[DecodedPlayerCheck.RATE / 2];
        for (int f = 0; f < pcm.length; f++) pcm[f] = (short) (f + 1); // Each frame says which it is.
        AudioSource.pcm = pcm;
        Audio audio = new Audio();
        Handler media = new Handler();
        AudioPlayer p = open(audio, media, true, loopStart, 0, 0, true);
        long deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(10);
        while (audio.laps < 2) {
            Runnable r = media.queue.poll(deadline - System.nanoTime(), TimeUnit.NANOSECONDS);
            DecodedPlayerCheck.check(r != null, "no loop " + audio.failure);
            r.run();
        }
        p.close();
        AudioTrack track = DecodedPlayerCheck.lastTrack();
        synchronized (track) {
            List<Float> samples = track.samples;
            int at = 0;
            while (samples.get(at) != 0) at++;
            eq(at, pcm.length, "frames in the first pass");
            while (samples.get(at) == 0) at++; // The silence that lets the track's last frames play.
            long frame = Math.round(samples.get(at) * 32768.0) - 1;
            eq(frame, Math.round(loopStart * DecodedPlayerCheck.RATE / 1e6), "the loop from " + loopStart + " us starts at frame");
        }
    }

    public static void main(String[] args) throws Exception {
        mediaPlayer();
        decodedPlayer(1999);
        decodedPlayer(101999);
        decodedPlayer(200437);
        System.out.println("ok");
    }
}
