package android.webkit;

import android.view.View;

public class WebChromeClient {
    public interface CustomViewCallback {
        void onCustomViewHidden();
    }

    public void onPermissionRequest(PermissionRequest request) {}

    public void onPermissionRequestCanceled(PermissionRequest request) {}

    public void onShowCustomView(View view, CustomViewCallback callback) {}

    public void onHideCustomView() {}

    public boolean onShowFileChooser(WebView web, ValueCallback<android.net.Uri[]> callback, FileChooserParams params) { return false; }

    public abstract static class FileChooserParams {
        public static final int MODE_OPEN = 0, MODE_OPEN_MULTIPLE = 1;
        public abstract int getMode();
        public abstract String[] getAcceptTypes();
    }
}
