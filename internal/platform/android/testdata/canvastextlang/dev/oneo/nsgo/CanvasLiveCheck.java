package dev.oneo.nsgo;

import android.content.Context;
import android.view.View;
import android.view.ViewParent;
import android.view.accessibility.AccessibilityEvent;
import android.view.accessibility.AccessibilityManager;
import java.util.Collection;
import java.util.Collections;

/** A canvas's live parts reach a screen reader only when neither it nor a view around it is hidden, before a batch and after. */
public final class CanvasLiveCheck {
    static int live;

    static final class Group extends View implements ViewParent {
        Group(Context context) { super(context); }

        @Override
        public boolean requestSendAccessibilityEvent(View child, AccessibilityEvent event) {
            if (event.changeTypes == AccessibilityEvent.CONTENT_CHANGE_TYPE_TEXT) live++;
            return true;
        }
    }

    static int draws;

    static void check(String when, CanvasNode canvas, Collection<View> shown, int want) {
        live = 0;
        draw(canvas);
        canvas.reportParts(shown);
        if (live != want) throw new AssertionError(when + ": " + live + " live changes, want " + want);
        canvas.reportParts(shown);
        if (live != want) throw new AssertionError(when + ": reported again without a drawing");
    }

    static void draw(CanvasNode canvas) {
        canvas.setOps(new byte[0], new int[0], new boolean[0], new CanvasPart[] {new CanvasPart(0, 0, 9, 9, 0, "score",
                "Score " + draws++, "", "", 0, 0, 0, 0, "", false, false, false, 0, 0, 1, 0)}, false);
    }

    public static void main(String[] args) {
        AccessibilityManager.enabled = true;
        Context context = new Context();
        Group root = new Group(context), page = new Group(context);
        CanvasNode canvas = new CanvasNode(context, () -> null);
        page.parent = root;
        canvas.parent = page;
        check("first drawing", canvas, Collections.emptyList(), 0);
        check("shown", canvas, Collections.emptyList(), 1);
        for (View v : new View[] {canvas, page, root}) {
            v.setImportantForAccessibility(View.IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS);
            check("hidden", canvas, Collections.emptyList(), 0);
            v.setImportantForAccessibility(View.IMPORTANT_FOR_ACCESSIBILITY_AUTO);
            check("shown again with the change", canvas, Collections.singleton(v), 0);
            check("shown again, then changed", canvas, Collections.emptyList(), 1);
            v.visibility = View.GONE;
            check("gone", canvas, Collections.emptyList(), 0);
            v.visibility = View.VISIBLE;
            check("back, then changed", canvas, Collections.emptyList(), 1);
        }
        // Two drawings in one batch are one change.
        draw(canvas);
        check("drawn twice", canvas, Collections.emptyList(), 1);
        System.out.println("ok");
    }
}
