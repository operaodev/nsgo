package android.webkit;

public class WebHistoryItem {
    private final String url;

    public WebHistoryItem(String url) {
        this.url = url;
    }

    public String getUrl() {
        return url;
    }
}
