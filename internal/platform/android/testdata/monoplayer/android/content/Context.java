package android.content;

import android.os.Handler;

public class Context {
    public static final int RECEIVER_NOT_EXPORTED = 4;

    public <T> T getSystemService(Class<T> type) { return null; }
    public Intent registerReceiver(BroadcastReceiver r, IntentFilter f, String permission, Handler h) { return null; }
    public Intent registerReceiver(BroadcastReceiver r, IntentFilter f, String permission, Handler h, int flags) { return null; }
    public void unregisterReceiver(BroadcastReceiver r) {}
}
