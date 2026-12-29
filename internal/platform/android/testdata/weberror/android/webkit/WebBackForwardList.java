package android.webkit;

import java.util.Collections;
import java.util.List;

public class WebBackForwardList {
    private final List<String> urls;
    private final int current;

    public WebBackForwardList(int size) {
        this(Collections.nCopies(size, "about:blank"), size - 1);
    }

    public WebBackForwardList(List<String> urls, int current) {
        this.urls = urls;
        this.current = current;
    }

    public int getSize() {
        return urls.size();
    }

    public int getCurrentIndex() {
        return current;
    }

    public WebHistoryItem getItemAtIndex(int index) {
        return index < 0 || index >= urls.size() ? null : new WebHistoryItem(urls.get(index));
    }
}
