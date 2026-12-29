package android.content;

import android.content.res.Resources;
import android.view.accessibility.AccessibilityManager;

public class Context {
    private final AccessibilityManager accessibility = new AccessibilityManager();
    private final Resources resources = new Resources();

    public Resources getResources() { return resources; }
    public String getPackageName() { return "dev.oneo.nsgo.test"; }
    public <T> T getSystemService(Class<T> serviceClass) { return serviceClass == AccessibilityManager.class ? serviceClass.cast(accessibility) : null; }
}
