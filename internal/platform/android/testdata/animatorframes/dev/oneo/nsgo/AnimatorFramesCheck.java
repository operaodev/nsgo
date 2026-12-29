package dev.oneo.nsgo;

import java.util.ArrayList;
import java.util.List;
import java.util.function.IntPredicate;

/** Hidden consumers stop asking for frames, and finite runs still end at their deadlines, as driver's animator_frames_test.go checks in Go. */
public final class AnimatorFramesCheck {
    private static final long MS = 1_000_000L;

    private static void check(String msg, boolean ok) {
        if (!ok) throw new AssertionError(msg);
    }

    private static Animator.Op op(int kind, int node) {
        Animator.Op o = new Animator.Op();
        o.kind = kind;
        o.node = node;
        return o;
    }

    private static Animator.Op bind(int view, int prop, int node) {
        Animator.Op o = op(Animator.BIND, node);
        o.view = view;
        o.prop = prop;
        return o;
    }

    private static Animator.Spec timing(int value, double to, long ms) {
        Animator.Spec s = new Animator.Spec();
        s.kind = Animator.TIMING;
        s.value = value;
        s.to = to;
        s.duration = ms * MS;
        s.easing = new Animator.Easing();
        return s;
    }

    private static Animator.Spec wrap(int kind, Animator.Spec... steps) {
        Animator.Spec s = new Animator.Spec();
        s.kind = kind;
        s.steps = steps;
        return s;
    }

    private static Animator.Op start(int id, Animator.Spec spec) {
        Animator.Op o = op(Animator.START, 0);
        o.id = id;
        o.animation = spec;
        return o;
    }

    public static void main(String[] args) {
        List<String> reports = new ArrayList<>();
        Animator a = new Animator((id, value, finished) -> reports.add(id + " " + finished));
        a.apply(op(Animator.CREATE_VALUE, 1));
        a.apply(op(Animator.CREATE_VALUE, 2));
        Animator.Op twice = op(Animator.CREATE_MATH, 3);
        twice.math = Animator.MATH_MUL;
        twice.aNode = 1;
        twice.bConst = 2;
        a.apply(twice);
        a.apply(bind(1, Animator.PROP_TRANSLATE_X, 3));
        for (int view = 2; view <= 50; view++) a.apply(bind(view, Animator.PROP_OPACITY, 2));
        a.changed((id, v) -> {});
        check("idle", !a.wantsFrames(id -> true) && a.deadline(0) == -1);

        // A finite run whose only consumer, reached through a derived node, is hidden.
        boolean[] shown = {false};
        int[] asked = {0};
        IntPredicate visible = id -> {
            asked[0]++;
            return id == 1 && shown[0];
        };
        a.apply(start(1, timing(1, 100, 200)));
        check("hidden run asks for frames", !a.wantsFrames(visible));
        int before = asked[0];
        check("hidden run asks again", !a.wantsFrames(visible) && asked[0] == before);
        check("hidden run stays running", a.running() && a.ending());
        check("an unstarted run is due now", a.deadline(5 * MS) == 5 * MS);
        a.step(5 * MS);
        long due = a.deadline(6 * MS);
        check("deadline " + due, due >= 205 * MS && due <= 207 * MS);

        // Only the views a step reaches change.
        a.step(105 * MS);
        List<Integer> changed = new ArrayList<>();
        a.changed((id, v) -> {
            changed.add(id);
            check("translate " + v.translateX, Math.abs(v.translateX - 100) < 0.01);
        });
        check("changed " + changed, changed.equals(List.of(1)));

        // Shown again, it asks for frames and draws the current value.
        shown[0] = true;
        a.invalidateVisibility();
        check("shown run asks for frames", a.wantsFrames(visible));
        a.markBoundDirty();
        check("shown run has values to draw", a.hasPending());
        shown[0] = false;
        a.invalidateVisibility();

        // Its deadline ends it, on time.
        a.step(due);
        check("reports " + reports, reports.equals(List.of("1 true")) && !a.running() && a.deadline(due) == -1);
        check("final value", a.valueOf(1) == 100);

        // An endless run has no deadline; beside a finite one, the finite one's counts.
        a.apply(start(2, wrap(Animator.LOOP, timing(1, 0, 1000))));
        a.step(1000 * MS);
        check("endless", !a.wantsFrames(visible) && a.deadline(1000 * MS) == -1);
        a.apply(start(3, wrap(Animator.PARALLEL, timing(2, 1, 500), wrap(Animator.LOOP, timing(4, 1, 100)))));
        a.apply(start(4, timing(2, 1, 300)));
        a.step(1000 * MS);
        due = a.deadline(1001 * MS);
        check("mixed deadline " + due, due >= 1300 * MS && due <= 1302 * MS);

        // A shown scroll view's sticky insets and a shown canvas are consumers too.
        a.bindSticky(60, new int[] {3, 3, 0});
        check("sticky", a.wantsFrames(id -> id == 60));
        a.forget(60);
        check("forgotten sticky", !a.wantsFrames(id -> id == 60));
        a.bindCanvas(61, new int[] {3});
        check("canvas", a.wantsFrames(id -> id == 61));
        a.bindCanvas(61, null);
        check("unbound canvas", !a.wantsFrames(id -> id == 61));

        // A display frame that stalled shifts the start once; a deadline step keeps real time.
        Animator f = new Animator((id, value, finished) -> {});
        f.apply(op(Animator.CREATE_VALUE, 1));
        f.apply(start(1, timing(1, 100, 200)));
        f.stepFrame(1000 * MS);
        f.stepFrame(1100 * MS);
        check("stalled frame " + f.valueOf(1), Math.abs(f.valueOf(1) - 100.0 / 60 / 0.2) < 0.5);
        Animator d = new Animator((id, value, finished) -> {});
        d.apply(op(Animator.CREATE_VALUE, 1));
        d.apply(start(1, timing(1, 100, 200)));
        d.step(1000 * MS);
        d.step(1100 * MS);
        check("late step " + d.valueOf(1), Math.abs(d.valueOf(1) - 50) < 0.01);
        System.out.println("ok");
    }
}
