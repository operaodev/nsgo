//go:build linux && !android

package linux

import (
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo/internal/appstartup"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

// The user proves who they are to polkit: the packages nsgo writes install an action of the app's own (appstartup.AuthenticationAction) that polkit allows only once the user authenticated, each time anew, in the dialog of the desktop's authentication agent. What the dialog takes, the password or a finger, is up to PAM's polkit-1 service, so the backend cannot ask for a finger alone, and a biometric-only request is unavailable.
//
// Every request runs on a goroutine of its own, as the calls block, the interactive one until the user is done, and answers on the main thread.

type authenticationRun struct {
	w            *window
	cancellation string        // CheckAuthorization's cancellation_id, unique to the connection
	done         chan struct{} // closed once polkit answered
	ended        bool          // the window closed; under authentications' lock
	asked        bool          // the interactive check is sent or about to be; under authentications' lock
}

var authentications = struct {
	sync.Mutex
	runs map[*authenticationRun]struct{}
	last uint64
}{runs: map[*authenticationRun]struct{}{}}

// biometric serves driver.ItemBiometricAvailability and driver.ItemBiometricAuthenticate.
func (w *window) biometric(it *driver.MountItem) {
	id := it.Count
	action := appstartup.AuthenticationAction(w.opts.ID)
	answer := func(index int) {
		w.post(func() {
			if !w.closing.Load() {
				w.engine.Dispatch(driver.Event{Kind: driver.EventBiometric, Count: id, Index: index})
			}
		})
	}
	switch {
	case action == "" || it.Kind == driver.ItemBiometricAuthenticate && !it.On:
		w.engine.Dispatch(driver.NoBiometric(it))
	case it.Kind == driver.ItemBiometricAuthenticate:
		run := newAuthentication(w)
		go func() { answer(run.authenticate(action)) }()
	case it.On:
		go func() {
			available := 0
			if authenticationReady(action) {
				available = 1
			}
			answer(available)
		}()
	default:
		go func() {
			kind := driver.BiometricNone
			if fingerEnrolled() && authenticationReady(action) {
				kind = driver.BiometricFingerprint
			}
			answer(kind)
		}()
	}
}

func newAuthentication(w *window) *authenticationRun {
	authentications.Lock()
	defer authentications.Unlock()
	authentications.last++
	run := &authenticationRun{w: w, cancellation: "nsgo-authentication-" + strconv.FormatUint(authentications.last, 10), done: make(chan struct{})}
	authentications.runs[run] = struct{}{}
	return run
}

// authenticate has polkit ask the user and returns driver's result.
func (run *authenticationRun) authenticate(action string) int {
	defer func() {
		authentications.Lock()
		delete(authentications.runs, run)
		authentications.Unlock()
		close(run.done)
	}()
	subject, err := polkitSelf()
	if err != nil {
		return driver.BiometricUnavailable
	}
	// Without a dialog first: polkit allows the action without asking to root, and where a rule of the administrator's says so, which proves nothing about who is there.
	if before, err := polkitCheck(subject, action, 0, "", systemCallTimeout); err != nil || !before.challenge {
		return driver.BiometricUnavailable
	}
	authentications.Lock()
	run.asked = !run.ended
	asked := run.asked
	authentications.Unlock()
	if !asked {
		return driver.BiometricCancelled
	}
	return authenticationResult(polkitCheck(subject, action, polkitAllowInteraction, run.cancellation, noCallTimeout))
}

// authenticationResult is driver's result for the answer of an interactive check.
func authenticationResult(answer polkitAnswer, err error) int {
	switch {
	case err != nil:
		return driver.BiometricUnavailable
	case answer.authorized:
		return driver.BiometricSuccess
	case answer.challenge:
		// No agent runs to ask the user.
		return driver.BiometricUnavailable
	case answer.dismissed:
		return driver.BiometricCancelled
	}
	return driver.BiometricFailure
}

// closeAuthentications ends w's dialogs as it closes. Where the app ends with w, polkit ends them itself once the process leaves the bus (polkit_backend_interactive_authority_system_bus_name_owner_changed).
func (w *window) closeAuthentications() {
	authentications.Lock()
	defer authentications.Unlock()
	for run := range authentications.runs {
		if run.w == w && !run.ended {
			run.ended = true
			if run.asked {
				go run.cancel()
			}
		}
	}
}

// cancel has polkit close the dialog, asking again until it does or has answered, as polkit knows no such check while the one another thread sends has yet to reach it.
func (run *authenticationRun) cancel() {
	for {
		reply, err := polkitCall("CancelCheckAuthorization", "(s)", "("+portalQuote(run.cancellation)+",)", systemCallTimeout)
		if err == nil {
			gVariantUnref(reply)
			return
		}
		select {
		case <-run.done:
			return
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// authenticationReady reports whether polkit would show the user a dialog for action, showing none: action is registered, the user has to authenticate for it, and an agent runs in their session.
func authenticationReady(action string) bool {
	subject, err := polkitSelf()
	if err != nil {
		return false
	}
	if answer, err := polkitCheck(subject, action, 0, "", systemCallTimeout); err != nil || !answer.challenge {
		return false
	}
	session, err := loginSession()
	return err == nil && polkitAgentRuns(probePolkitAgent(session))
}

// polkitSelf is this process as polkit's subject, by its name on the system bus: the bus vouches for who holds a name, where a process ID can pass to another process before polkit looks at it.
func polkitSelf() (string, error) {
	bus, err := systemBus()
	if err != nil {
		return "", err
	}
	return "('system-bus-name', {'name': <" + portalQuote(goString(gDBusConnectionGetUniqueName(bus))) + ">})", nil
}

// fingerEnrolled reports whether fprintd has a finger of this user for its default reader. Neither call shows a dialog: fprintd asks polkit with one only for calls that allow it in their message's flags.
func fingerEnrolled() bool {
	const name, iface = "net.reactivated.Fprint", "net.reactivated.Fprint"
	reply, err := systemCall(name, "/net/reactivated/Fprint/Manager", iface+".Manager", "GetDefaultDevice", "()", "()", systemCallTimeout)
	if err != nil {
		return false
	}
	device := portalTupleText(reply, 0)
	gVariantUnref(reply)
	if !strings.HasPrefix(device, "/") {
		return false
	}
	// An empty user name is the caller's.
	reply, err = systemCall(name, device, iface+".Device", "ListEnrolledFingers", "(s)", "('',)", systemCallTimeout)
	if err != nil {
		return false
	}
	defer gVariantUnref(reply)
	fingers := gVariantGetChildValue(reply, 0)
	defer gVariantUnref(fingers)
	return gVariantNChildren(fingers) > 0
}
