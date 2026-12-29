package dev.oneo.nsgo;

import java.util.ArrayList;
import java.util.List;

public final class HardwareKeysCheck {
    static final class Host implements HardwareKeys.Host {
        int target = 7, fieldID, request;
        boolean held, multiline, composing, ancestorHears;
        Runnable timeout;
        final List<String> reports = new ArrayList<>(), passed = new ArrayList<>();
        public int target(HardwareKeys.Event e, int modifiers) {
            if (fieldID != 0) {
                return ancestorHears && HardwareKeys.inputPassesKey(e.name, modifiers, multiline, composing) ? fieldID : -1;
            }
            return target;
        }
        public boolean heldKeys() { return held; }
        public void send(int id, int node, HardwareKeys.Event e) {
            if (id != 0) request = id;
            reports.add(node + ":" + e.name + ":" + (e.down ? "down" : "up") + ":" + e.modifiers + ":" + e.repeat);
        }
        public void fallback(HardwareKeys.Event e) { passed.add(e.name + (e.down ? "+" : "-")); }
        public void schedule(Runnable action) { timeout = action; }
        public void unschedule(Runnable action) { if (timeout == action) timeout = null; }
    }

    static HardwareKeys.Event key(int code, String name, boolean down, boolean repeat) {
        return new HardwareKeys.Event(code, 0, code, name, 0, down, repeat, null);
    }

    static void check(boolean value, String why) { if (!value) throw new AssertionError(why); }

    public static void main(String[] args) {
        check(!HardwareKeys.holdsShortcut(0, 'a', 'a'), "a bare key is a shortcut");
        check(!HardwareKeys.holdsShortcut(1, 'A', 'a'), "Shift is a shortcut");
        check(HardwareKeys.holdsShortcut(HardwareKeys.META_CTRL_ON, 0, 'c'), "Ctrl+C is no shortcut");
        check(HardwareKeys.holdsShortcut(HardwareKeys.META_ALT_ON | 0x10, 0, 'f'), "left Alt+F is no shortcut");
        check(HardwareKeys.holdsShortcut(HardwareKeys.META_META_ON, 0, 'k'), "Meta+K is no shortcut");
        check(!HardwareKeys.holdsShortcut(HardwareKeys.META_ALT_ON | HardwareKeys.META_ALT_RIGHT_ON, '@', 'q'), "AltGr+Q typing @ is a shortcut");
        check(HardwareKeys.holdsShortcut(HardwareKeys.META_ALT_ON | HardwareKeys.META_ALT_RIGHT_ON, 0, 'q'), "right Alt with no AltGr character is no shortcut");
        Host host = new Host();
        HardwareKeys keys = new HardwareKeys(host);
        check(keys.dispatch(key(1, "k", true, false)), "focused down was not captured");
        keys.dispatch(key(1, "k", false, false));
        check(host.passed.isEmpty() && host.reports.size() == 1, "release overtook consume answer");
        keys.reply(host.request, true);
        check(host.reports.equals(List.of("7:k:down:0:false", "7:k:up:0:false")), "consumed release did not follow down");
        check(host.passed.isEmpty(), "consumed key reached native fallback");

        host.reports.clear();
        keys.dispatch(key(2, "x", true, false));
        int first = host.request;
        keys.dispatch(key(2, "x", true, true));
        host.target = 9;
        keys.dispatch(key(2, "x", false, false));
        keys.reply(first, false);
        check(host.request != first, "repeat did not wait for initial answer");
        keys.reply(host.request, false);
        check(host.reports.equals(List.of("7:x:down:0:false", "7:x:down:0:true", "7:x:up:0:false")), "repeat or original release target changed");
        check(host.passed.equals(List.of("x+", "x+", "x-")), "unconsumed keys lost native actions");

        host.reports.clear(); host.passed.clear();
        keys.dispatch(key(3, "shift", true, false));
        keys.dispatch(key(4, "a", true, false));
        keys.reply(host.request, true);
        keys.dispatch(key(4, "a", false, false));
        keys.dispatch(key(3, "shift", false, false));
        check(host.reports.equals(List.of("9:shift:down:4:false", "9:a:down:4:false", "9:a:up:4:false", "9:shift:up:0:false")), "modifier tracking disagrees with native held keys");

        host.reports.clear(); host.passed.clear();
        keys.dispatch(key(5, "b", true, false));
        int expired = host.request;
        keys.dispatch(key(5, "b", false, false));
        final boolean[] idle = {false};
        keys.whenIdle(() -> idle[0] = true);
        host.timeout.run();
        keys.reply(expired, false);
        check(idle[0] && host.reports.equals(List.of("9:b:down:0:false", "9:b:up:0:false")), "dropped reply left keys held or test waiting");
        check(host.passed.isEmpty(), "expired native continuation was replayed");

        host.reports.clear();
        keys.dispatch(key(6, "c", true, false));
        keys.cancel();
        keys.reply(host.request, false);
        check(host.reports.equals(List.of("9:c:down:0:false", "9:c:up:0:false")), "teardown did not release pending down");

        host.reports.clear(); host.target = 7;
        keys.dispatch(key(9, "k", true, false));
        int old = host.request;
        keys.dispatch(key(10, "y", true, false));
        host.target = 9;
        keys.reply(old, true);
        keys.reply(host.request, true);
        keys.dispatch(key(9, "k", false, false));
        keys.dispatch(key(10, "y", false, false));
        check(host.reports.equals(List.of("7:k:down:0:false", "7:y:down:0:false", "7:k:up:0:false", "7:y:up:0:false")), "queued down forgot the focus at arrival");

        host.target = -1; host.held = true;
        check(!keys.dispatch(key(7, "d", true, false)), "native editor key was observed");
        host.target = 0; host.reports.clear();
        check(keys.dispatch(key(8, "e", true, false)), "surface held-key observer missed a down");
        keys.dispatch(key(8, "e", true, true));
        keys.dispatch(key(8, "e", false, false));
        check(host.reports.equals(List.of("0:e:down:0:false", "0:e:up:0:false")), "surface held keys did not receive both halves alone, without the repeat");

        // HardwareKeys.inputPassesKey matches driver.InputPassesKey across Tab and F1..F24.
        check(HardwareKeys.inputPassesKey("tab", 0, false, false), "single-line Tab did not pass");
        check(HardwareKeys.inputPassesKey("tab", 4, false, false), "single-line Shift+Tab did not pass");
        check(!HardwareKeys.inputPassesKey("tab", 1, false, false), "Ctrl+Tab passed");
        check(!HardwareKeys.inputPassesKey("tab", 2, false, false), "Alt+Tab passed");
        check(!HardwareKeys.inputPassesKey("tab", 8, false, false), "Meta+Tab passed");
        check(!HardwareKeys.inputPassesKey("tab", 0, true, false), "multiline Tab passed");
        check(!HardwareKeys.inputPassesKey("tab", 0, false, true), "composing Tab passed");
        check(HardwareKeys.inputPassesKey("f1", 0, false, false), "F1 did not pass");
        check(HardwareKeys.inputPassesKey("f6", 4, true, false), "multiline Shift+F6 did not pass");
        check(HardwareKeys.inputPassesKey("f24", 1, true, false), "Ctrl+F24 did not pass");
        check(!HardwareKeys.inputPassesKey("f0", 0, false, false), "F0 passed");
        check(!HardwareKeys.inputPassesKey("f05", 0, false, false), "F05 passed");
        check(!HardwareKeys.inputPassesKey("f25", 0, false, false), "F25 passed");
        check(!HardwareKeys.inputPassesKey("f6", 0, false, true), "composing F6 passed");
        check(!HardwareKeys.inputPassesKey("a", 0, false, false), "letter passed");

        // Focused single-line field with an ancestor listener passes Tab and F1..F24 while bypassing normal typing.
        host.reports.clear(); host.passed.clear();
        host.fieldID = 42; host.multiline = false; host.composing = false; host.ancestorHears = true;
        check(!keys.dispatch(key(11, "a", true, false)), "typing key in focused field should bypass HardwareKeys");
        check(keys.dispatch(key(12, "tab", true, false)), "single-line Tab with ancestor listener was not captured");
        keys.dispatch(key(12, "tab", false, false));
        keys.reply(host.request, true);
        check(host.reports.equals(List.of("42:tab:down:0:false", "42:tab:up:0:false")) && host.passed.isEmpty(),
                "consumed field Tab did not report down/up or leaked to fallback");

        // Unconsumed Shift+Tab runs native fallback (moving focus away) and still delivers up to field 42.
        host.reports.clear(); host.passed.clear();
        HardwareKeys.Event shiftTabDown = new HardwareKeys.Event(13, 0, 13, "tab", 4, true, false, null);
        HardwareKeys.Event shiftTabUp = new HardwareKeys.Event(13, 0, 13, "tab", 4, false, false, null);
        check(keys.dispatch(shiftTabDown), "single-line Shift+Tab was not captured");
        keys.reply(host.request, false);
        host.fieldID = 99; host.ancestorHears = false; // focus moved to a field with no key ancestor
        check(keys.dispatch(shiftTabUp), "release of passed Shift+Tab was lost after focus move");
        check(host.reports.equals(List.of("42:tab:down:4:false", "42:tab:up:4:false")),
                "unconsumed Shift+Tab release did not pair with original field");
        check(host.passed.equals(List.of("tab+", "tab-")), "unconsumed Shift+Tab did not run native fallback");

        // Active IME composition or missing ancestor listener skips passthrough even when heldKeys is enabled.
        host.reports.clear(); host.passed.clear();
        host.fieldID = 42; host.ancestorHears = true; host.composing = true;
        check(!keys.dispatch(key(14, "f5", true, false)), "composing field passed F5");
        host.composing = false; host.ancestorHears = false;
        check(!keys.dispatch(key(15, "f5", true, false)), "field without key ancestor passed F5");
        host.ancestorHears = true; host.multiline = true;
        check(!keys.dispatch(key(16, "tab", true, false)), "multiline field passed Tab");
        check(keys.dispatch(key(17, "f13", true, false)), "multiline field did not pass F13");
        keys.reply(host.request, true);
        keys.dispatch(key(17, "f13", false, false));
        check(host.reports.equals(List.of("42:f13:down:0:false", "42:f13:up:0:false")), "multiline F13 report mismatch");
        System.out.println("hardware key continuations passed");
    }
}
