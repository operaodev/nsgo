package android.os;

public class Handler {
    public int postDelayedCalls;
    public void removeCallbacks(Runnable r) {}
    public boolean postDelayed(Runnable r, long delayMillis) {
        postDelayedCalls++;
        return true;
    }
}
