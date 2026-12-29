//go:build linux && !android

package linux

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

const authenticationTestID = "dev.nsgo.Auth_test"

// polkitFixture is testdata/polkit_fixture.py, on a private bus that is this process's system bus.
type polkitFixture struct {
	t       *testing.T
	in      io.Writer
	out     *bufio.Reader
	logPath string
}

// startPolkitFixture runs t again in a process of its own, whose system bus is a private one, as GDBus connects to a system bus once per process, and there returns the fixture. It returns nil in the process it was called in, once the other passed.
func startPolkitFixture(t *testing.T) *polkitFixture {
	t.Helper()
	const own = "NSGO_TEST_POLKIT_BUS"
	if os.Getenv(own) == "" {
		daemon, err := exec.LookPath("dbus-daemon")
		if err != nil {
			t.Skip("needs dbus-daemon")
		}
		if err := exec.Command("python3", "-c", "import dbus, dbus.service, dbus.mainloop.glib; from gi.repository import GLib").Run(); err != nil {
			t.Skip("needs python3 with dbus-python and PyGObject")
		}
		bus := exec.Command(daemon, "--session", "--nofork", "--print-address=1")
		out, err := bus.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := bus.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = bus.Process.Kill(); _ = bus.Wait() })
		address, err := bufio.NewReader(out).ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(exe, "-test.run=^"+t.Name()+"$", "-test.v", "-test.timeout=120s")
		cmd.Env = append(os.Environ(), own+"=1", "DBUS_SYSTEM_BUS_ADDRESS="+strings.TrimSpace(address))
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("on the private bus: %v\n%s", err, output)
		}
		if strings.Contains(string(output), "--- SKIP") {
			t.Skipf("%s", output)
		}
		return nil
	}
	f := &polkitFixture{t: t, logPath: filepath.Join(t.TempDir(), "calls.log")}
	fixture := exec.Command("python3", "testdata/polkit_fixture.py")
	fixture.Env = append(os.Environ(), "DBUS_SESSION_BUS_ADDRESS="+os.Getenv("DBUS_SYSTEM_BUS_ADDRESS"), "POLKIT_FIXTURE_LOG="+f.logPath)
	fixture.Stderr = os.Stderr
	in, err := fixture.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := fixture.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = fixture.Process.Kill(); _ = fixture.Wait() })
	f.in, f.out = in, bufio.NewReader(out)
	f.expect("ready")
	return f
}

func (f *polkitFixture) expect(want string) {
	f.t.Helper()
	if line, err := f.out.ReadString('\n'); err != nil || strings.TrimSpace(line) != want {
		f.t.Fatalf("the polkit fixture said %q, %v, want %q", line, err, want)
	}
}

// set changes the fixture's settings, each "setting value".
func (f *polkitFixture) set(settings ...string) {
	f.t.Helper()
	for _, s := range settings {
		if _, err := io.WriteString(f.in, s+"\n"); err != nil {
			f.t.Fatal(err)
		}
		f.expect("ok")
	}
}

// calls takes the calls logged since it was last called.
func (f *polkitFixture) calls() string {
	f.t.Helper()
	data, err := os.ReadFile(f.logPath)
	if err != nil && !os.IsNotExist(err) {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(f.logPath, nil, 0o600); err != nil {
		f.t.Fatal(err)
	}
	return string(data)
}

// await waits for a logged call that begins with want.
func (f *polkitFixture) await(want string) {
	f.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		data, _ := os.ReadFile(f.logPath)
		if strings.HasPrefix(string(data), want) || strings.Contains(string(data), "\n"+want) {
			return
		}
		if time.Now().After(deadline) {
			f.t.Fatalf("the polkit fixture's log lacks %q:\n%s", want, data)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// authenticationWindows opens an app with two windows and returns the scopes of both and the second one.
func authenticationWindows(t *testing.T, id string) (first, second *core.Scope, window *core.Window) {
	t.Helper()
	type opened struct {
		first, second *core.Scope
		window        *core.Window
	}
	ready := make(chan opened, 1)
	app := core.AppRoot(func(cx *core.Scope) {
		cx.SetShutdownMode(core.ShutdownOnExplicit)
		var o opened
		open := func(title string, scope **core.Scope) *core.Window {
			return cx.OpenWindow(core.WindowOptions{Title: title, Width: 160, Height: 120}, func(cx *core.Scope) core.Node {
				*scope = cx
				return core.View{}
			})
		}
		open("nsgo-authentication-first", &o.first)
		o.window = open("nsgo-authentication-second", &o.second)
		ready <- o
	})
	w := startTestWindow(t, app, Options{ID: id, Title: "nsgo-authentication", Width: 160, Height: 120, Hidden: true})
	t.Cleanup(func() { w.onLoop(t, w.close) })
	select {
	case o := <-ready:
		return o.first, o.second, o.window
	case <-time.After(20 * time.Second):
		t.Fatal("the windows did not render")
	}
	return nil, nil, nil
}

// answered waits for the answer ask sends to its channel, asking on cx's goroutine.
func answered[T any](t *testing.T, cx *core.Scope, ask func(chan<- T)) T {
	t.Helper()
	got := make(chan T, 2)
	cx.Post(func() { ask(got) })
	select {
	case v := <-got:
		// A second answer to the request would come on the goroutine's next turns.
		turn := make(chan struct{})
		cx.Post(func() { cx.Post(func() { close(turn) }) })
		<-turn
		if len(got) > 0 {
			t.Fatal("the request was answered twice")
		}
		return v
	case <-time.After(20 * time.Second):
		t.Fatal("the request was not answered")
	}
	panic("unreachable")
}

// TestAuthenticateUserThroughPolkit has an app authenticate its user and ask what is available, against a polkit, an agent and an fprintd of the test's own, on the desktops they make: each answer comes once, and only AuthenticateUser with the device's credential ever shows a dialog.
func TestAuthenticateUserThroughPolkit(t *testing.T) {
	if testing.Short() {
		t.Skip("opens windows")
	}
	f := startPolkitFixture(t)
	if f == nil {
		return
	}
	cx, _, _ := authenticationWindows(t, authenticationTestID)
	const action = "dev.nsgo.Auth-test.authenticate"
	for _, tc := range []struct {
		name       string
		settings   []string
		result     core.BiometricResult
		credential bool
		kind       core.BiometricKind
		dialog     bool
	}{
		{name: "no polkit", settings: []string{"polkit off", "action " + action, "fingers right-thumb"}, result: core.BiometricUnavailable},
		{name: "no policy", settings: []string{"polkit on", "action dev.nsgo.other.authenticate"}, result: core.BiometricUnavailable},
		{name: "authenticated", settings: []string{"action " + action, "fingers reader"}, result: core.BiometricSuccess, credential: true, dialog: true},
		{name: "refused", settings: []string{"user refuse", "fingers none"}, result: core.BiometricFailure, credential: true, dialog: true},
		{name: "dismissed", settings: []string{"user dismiss", "fingers right-thumb,left-thumb"}, result: core.BiometricCancelled, credential: true, kind: core.BiometricFingerprint, dialog: true},
		{name: "no agent", settings: []string{"user success", "agent off"}, result: core.BiometricUnavailable},
		// polkit answers these without asking anybody, which proves nothing about who is there.
		{name: "allowed to anybody", settings: []string{"agent on", "rule yes"}, result: core.BiometricUnavailable},
		{name: "allowed to nobody", settings: []string{"rule no"}, result: core.BiometricUnavailable},
		{name: "authenticated again", settings: []string{"rule ask"}, result: core.BiometricSuccess, credential: true, kind: core.BiometricFingerprint, dialog: true},
	} {
		f.set(tc.settings...)
		f.calls()
		if got := answered(t, cx, func(c chan<- bool) { cx.DeviceCredentialAvailable(func(ok bool) { c <- ok }) }); got != tc.credential {
			t.Errorf("%s: DeviceCredentialAvailable = %v, want %v", tc.name, got, tc.credential)
		}
		if got := answered(t, cx, func(c chan<- core.BiometricKind) { cx.BiometricAvailability(func(k core.BiometricKind) { c <- k }) }); got != tc.kind {
			t.Errorf("%s: BiometricAvailability = %v, want %v", tc.name, got, tc.kind)
		}
		if got := answered(t, cx, func(c chan<- core.BiometricResult) {
			cx.AuthenticateBiometric("Unlock", func(r core.BiometricResult) { c <- r })
		}); got != core.BiometricUnavailable {
			t.Errorf("%s: AuthenticateBiometric = %v, want unavailable, as polkit falls back to the password", tc.name, got)
		}
		calls := f.calls()
		for line := range strings.Lines(calls) {
			if fields := strings.Fields(line); fields[0] == "dialog" || fields[0] == "check" && fields[3] != "0" {
				t.Errorf("%s: asking what is available may show a dialog:\n%s", tc.name, calls)
				break
			}
		}
		if registered := strings.Count(calls, "register /"); registered != strings.Count(calls, "unregister /")*2 {
			t.Errorf("%s: the agent registered to find the session's stays:\n%s", tc.name, calls)
		}
		if got := answered(t, cx, func(c chan<- core.BiometricResult) {
			cx.AuthenticateUser("Unlock", core.UserAuthOptions{AllowDeviceCredential: true}, func(r core.BiometricResult) { c <- r })
		}); got != tc.result {
			t.Errorf("%s: AuthenticateUser = %v, want %v", tc.name, got, tc.result)
		}
		if calls := f.calls(); strings.Contains(calls, "dialog") != tc.dialog {
			t.Errorf("%s: AuthenticateUser showed a dialog = %v, want %v:\n%s", tc.name, !tc.dialog, tc.dialog, calls)
		}
	}
}

// TestAuthenticationWithoutAnID asks from an app without an ID, which has no action: it is unavailable and polkit is never asked.
func TestAuthenticationWithoutAnID(t *testing.T) {
	if testing.Short() {
		t.Skip("opens windows")
	}
	f := startPolkitFixture(t)
	if f == nil {
		return
	}
	f.set("polkit on", "action authenticate", "fingers right-thumb")
	cx, _, _ := authenticationWindows(t, "")
	if got := answered(t, cx, func(c chan<- core.BiometricResult) {
		cx.AuthenticateUser("Unlock", core.UserAuthOptions{AllowDeviceCredential: true}, func(r core.BiometricResult) { c <- r })
	}); got != core.BiometricUnavailable {
		t.Errorf("AuthenticateUser = %v, want unavailable", got)
	}
	if got := answered(t, cx, func(c chan<- bool) { cx.DeviceCredentialAvailable(func(ok bool) { c <- ok }) }); got {
		t.Error("DeviceCredentialAvailable = true")
	}
	if calls := f.calls(); strings.Contains(calls, "check") {
		t.Errorf("polkit was asked:\n%s", calls)
	}
}

// TestClosingAWindowEndsItsAuthentication closes the window that asked while polkit's dialog is open, before polkit has the check to cancel, and before the dialog opens: the dialog closes, or never opens, the app's other window keeps its own dialog and stays responsive meanwhile.
func TestClosingAWindowEndsItsAuthentication(t *testing.T) {
	if testing.Short() {
		t.Skip("opens windows")
	}
	f := startPolkitFixture(t)
	if f == nil {
		return
	}
	f.set("polkit on", "action dev.nsgo.Auth-test.authenticate", "user wait")
	cx, second, window := authenticationWindows(t, authenticationTestID)
	results := make(chan core.BiometricResult, 8)
	ask := func(cx *core.Scope) {
		cx.Post(func() {
			cx.AuthenticateUser("Unlock", core.UserAuthOptions{AllowDeviceCredential: true}, func(r core.BiometricResult) { results <- r })
		})
	}
	id := func(n string) string { return "nsgo-authentication-" + n }

	ask(cx)
	f.await("dialog " + id("1"))
	ask(second)
	f.await("dialog " + id("2"))
	// polkit does not know the check the first two times, as when its cancellation overtakes it.
	f.set("unknown 2")
	cx.Post(window.Close)
	f.await("cancel " + id("2"))
	if calls := f.calls(); strings.Count(calls, "unknown "+id("2")) != 2 || strings.Contains(calls, "cancel "+id("1")) {
		t.Errorf("closing the second window called\n%s\nwant its check cancelled, and the first window's left alone", calls)
	}

	var third *core.Window
	opened := make(chan *core.Scope, 1)
	cx.Post(func() {
		third = cx.OpenWindow(core.WindowOptions{Title: "nsgo-authentication-third", Width: 160, Height: 120}, func(cx *core.Scope) core.Node {
			cx.Post(func() { opened <- cx })
			return core.View{}
		})
	})
	f.set("hold on")
	ask(<-opened)
	f.await("check system-bus-name dev.nsgo.Auth-test.authenticate 0")
	closed := make(chan struct{})
	cx.Post(func() { third.Close(); close(closed) })
	<-closed
	deadline := time.Now().Add(10 * time.Second)
	for ended := false; !ended; {
		if time.Now().After(deadline) {
			t.Fatal("the third window's request did not end")
		}
		authentications.Lock()
		for run := range authentications.runs {
			ended = ended || run.ended && run.cancellation == id("3")
		}
		authentications.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	f.set("hold off")
	for busy := true; busy; {
		if time.Now().After(deadline) {
			t.Fatal("the third window's request did not finish")
		}
		authentications.Lock()
		busy = len(authentications.runs) > 1
		authentications.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	if calls := f.calls(); strings.Contains(calls, "dialog") {
		t.Errorf("a dialog opened for a closed window:\n%s", calls)
	}
	if len(results) > 0 {
		t.Errorf("a request was answered %v with its dialog open or its window closed", <-results)
	}
}
