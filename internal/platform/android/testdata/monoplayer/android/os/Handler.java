package android.os;

import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.LinkedBlockingQueue;

/** Queues what is posted for the check to run, as the media looper would, and keeps what is delayed with its delay. */
public class Handler {
    public final LinkedBlockingQueue<Runnable> queue = new LinkedBlockingQueue<>();
    public final Map<Runnable, Long> delayed = new ConcurrentHashMap<>();

    public boolean post(Runnable r) { return queue.add(r); }
    public boolean postDelayed(Runnable r, long delayMillis) { delayed.put(r, delayMillis); return true; }
    public void removeCallbacks(Runnable r) { delayed.remove(r); }
}
