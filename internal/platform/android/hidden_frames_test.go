package android

import (
	"os"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/testhost"
)

// TestHiddenAnimationsTakeNoFrames runs NsgoView's frame scheduling on the JVM
// over a counting Choreographer and Handler: an animation whose views are
// hidden, or whose window is, posts one timer at its end instead of display
// frames, an endless one posts nothing, and both draw at once when shown again.
func TestHiddenAnimationsTakeNoFrames(t *testing.T) {
	testhost.RequireSource(t)
	source, err := os.ReadFile("java/dev/oneo/nsgo/NsgoView.java")
	if err != nil {
		t.Fatal(err)
	}
	const start, end = "    private boolean nodeVisible(int id) {", "    /** Whether this view's window shows, so its clock can tick. */"
	_, rest, ok := strings.Cut(string(source), start)
	body, _, found := strings.Cut(rest, end)
	if !ok || !found {
		t.Fatal("missing NsgoView's frame scheduling")
	}
	runJava(t, "HiddenFramesCheck", `package dev.oneo.nsgo;

interface ViewParent {}

class View implements ViewParent {
    static final int VISIBLE = 0, GONE = 8;
    View parent;
    int visibility;
    ViewParent getParent() { return parent; }
    int getVisibility() { return visibility; }
}

class Choreographer {
    interface FrameCallback { void doFrame(long now); }
    static final Choreographer one = new Choreographer();
    FrameCallback posted;
    int frames;
    static Choreographer getInstance() { return one; }
    void postFrameCallback(FrameCallback c) { posted = c; frames++; }
    void removeFrameCallback(FrameCallback c) { posted = null; }
}

class HiddenFramesCheck extends View {
    static class Handler {
        Runnable posted;
        long delay;
        int timers;
        void postDelayed(Runnable r, long ms) { posted = r; delay = ms; timers++; }
        void removeCallbacks(Runnable r) { posted = null; }
    }
    static class Node { View view; }

    static final long MS = 1_000_000L;
    static final Choreographer display = Choreographer.one;
    final Handler ui = new Handler();
    final java.util.Map<Integer, Node> nodes = new java.util.HashMap<>();
    final java.util.List<String> reports = new java.util.ArrayList<>();
    final Animator animator = new Animator((id, value, finished) -> reports.add(id + " " + finished));
    final java.util.List<Object> moving = new java.util.ArrayList<>(), ghosts = new java.util.ArrayList<>();
    final Choreographer.FrameCallback tick = this::tick;
    final Runnable animatorDeadline = this::onAnimatorDeadline;
    boolean windowShows = true, ticking, frameWanted, measuring, animatorDeadlineOn;
    long animatorDeadlineAt;
    int drawn, handed;

    boolean isAttachedToWindow() { return true; }
    int getWindowVisibility() { return windowShows ? VISIBLE : GONE; }
    boolean isVisibleInWindow() { return windowShows; }
    void handFrame() { handed++; }
    void applyAnimated() { animator.changed((id, v) -> drawn++); }

    private void tick(long now) {
        ticking = false;
        animator.stepFrame(now);
        applyAnimated();
        if (animatorWantsFrames() || frameWanted) startTicking();
        else syncAnimatorDeadline();
    }

`+start+body+`
    static void check(String msg, boolean ok) {
        if (!ok) throw new AssertionError(msg);
    }

    void start(int id, long ms, boolean loop) {
        Animator.Spec s = new Animator.Spec();
        s.kind = Animator.TIMING;
        s.value = 1;
        s.to = id;
        s.duration = ms * MS;
        s.easing = new Animator.Easing();
        if (loop) {
            Animator.Spec l = new Animator.Spec();
            l.kind = Animator.LOOP;
            l.steps = new Animator.Spec[] {s};
            s = l;
        }
        Animator.Op o = new Animator.Op();
        o.kind = Animator.START;
        o.id = id;
        o.animation = s;
        animator.apply(o);
        visibilityChanged();
    }

    void frame() {
        Choreographer.FrameCallback c = display.posted;
        display.posted = null;
        c.doFrame(System.nanoTime());
    }

    /** Runs the timer once it is due. */
    void timer() throws InterruptedException {
        Thread.sleep(ui.delay);
        Runnable r = ui.posted;
        ui.posted = null;
        r.run();
    }

    public static void main(String[] args) throws InterruptedException {
        HiddenFramesCheck v = new HiddenFramesCheck();
        View page = new View(), box = new View();
        page.parent = v;
        box.parent = page;
        Node n = new Node();
        n.view = box;
        v.nodes.put(7, n);
        Animator.Op o = new Animator.Op();
        o.kind = Animator.CREATE_VALUE;
        o.node = 1;
        v.animator.apply(o);
        o = new Animator.Op();
        o.kind = Animator.BIND;
        o.node = 1;
        o.view = 7;
        o.prop = Animator.PROP_TRANSLATE_X;
        v.animator.apply(o);

        // Hidden with its page, a finite run takes a timer and no frame, and ends on time.
        page.visibility = GONE;
        long began = System.nanoTime();
        v.start(2, 120, false);
        check("a hidden run took a frame", display.frames == 0 && !v.ticking);
        while (v.animator.running()) v.timer();
        long took = (System.nanoTime() - began) / MS;
        check("ended after " + took + " ms", took >= 119 && v.reports.equals(java.util.List.of("2 true")));
        check(v.ui.timers + " timers", v.ui.timers == 2 && v.ui.posted == null && display.frames == 0);

        // An endless one waits for nothing at all.
        v.start(3, 100, true);
        check("a hidden loop is scheduled", display.posted == null && v.ui.posted == null);

        // Shown, it runs with the display; hidden and shown again, it draws at once where it is by now.
        page.visibility = VISIBLE;
        v.visibilityChanged();
        v.frame();
        page.visibility = GONE;
        v.visibilityChanged();
        check("a loop hidden again is scheduled", display.posted == null && v.ui.posted == null);
        Thread.sleep(30);
        int drawn = v.drawn;
        page.visibility = VISIBLE;
        v.visibilityChanged();
        check("not drawn as it shows", v.drawn == drawn + 1);
        check("no frame as it shows", display.posted != null);
        v.frame();
        v.frame();
        check("frames stopped while shown", display.posted != null && v.ui.posted == null);

        // Hidden again, or with its window, it gives up the frame it waits for.
        box.visibility = GONE;
        v.visibilityChanged();
        check("still ticking hidden", display.posted == null && !v.ticking);
        box.visibility = VISIBLE;
        v.visibilityChanged();
        v.windowShows = false;
        v.visibilityChanged();
        check("still ticking behind a hidden window", display.posted == null && !v.ticking);

        // A frame the app waits for is kept.
        v.windowShows = true;
        v.visibilityChanged();
        v.frameWanted = true;
        v.windowShows = false;
        v.visibilityChanged();
        check("dropped the app's frame", display.posted != null);
        v.frame();
        check("the app's frame was not handed on", v.handed == 1 && display.posted == null);
        System.out.println("ok");
    }
}`, "Animator.java", "Protocol.java")
}
