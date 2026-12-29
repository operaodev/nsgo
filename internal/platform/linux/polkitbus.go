//go:build linux && !android

package linux

import (
	"errors"
	"strconv"
	"strings"
	"sync"
)

// The updater, which installs packages through pkexec, and user authentication both ask polkit (org.freedesktop.PolicyKit1), through this file's calls on the system bus. The functions named in its comments are polkit's own, in src/polkitbackend/polkitbackendinteractiveauthority.c.

const (
	polkitName  = "org.freedesktop.PolicyKit1"
	polkitPath  = "/org/freedesktop/PolicyKit1/Authority"
	polkitIface = "org.freedesktop.PolicyKit1.Authority"

	// polkitAllowInteraction is CheckAuthorizationFlags' AllowUserInteraction, without which a check never shows a dialog.
	polkitAllowInteraction = 1

	// systemCallTimeout bounds, in milliseconds, a call that waits for a service and never for the user.
	systemCallTimeout = 5000
	// noCallTimeout is G_MAXINT, GDBus's way to wait as long as the call takes.
	noCallTimeout = 1<<31 - 1
)

var (
	errPolkitMissing = errors.New("polkit is not running")
	// errNoGLib says the process loaded no GLib to reach D-Bus with, which leaves telling whether pkexec can get administrator rights to pkexec.
	errNoGLib = errors.New("GLib is not loaded")
)

var bindPolkit = sync.OnceFunc(func() {
	bindInputSources()
	bindGlobalHotKeys()
	bindSecrets()
})

var (
	systemBusMu  sync.Mutex
	systemBusVal uintptr
)

// systemBus is the shared connection to the system bus: errNoGLib for a process that loaded no GLib, errPolkitMissing where it reaches no system bus, and polkit with it.
func systemBus() (uintptr, error) {
	if gioLib == 0 || glibLib == 0 || gErrorFree == nil {
		return 0, errNoGLib
	}
	systemBusMu.Lock()
	defer systemBusMu.Unlock()
	if systemBusVal == 0 {
		bindPolkit()
		const busSystem = 1
		var gerr uintptr
		bus := gBusGetSync(busSystem, 0, &gerr)
		if gerr != 0 {
			gErrorFree(gerr)
			return 0, errPolkitMissing
		}
		systemBusVal = bus
	}
	return systemBusVal, nil
}

// systemCall calls method on the system bus with args, the text form of a tuple of signature, and returns its reply, which the caller unrefs. It blocks for timeout milliseconds at most, so it is never called on the main thread.
func systemCall(name, path, iface, method, signature, args string, timeout int32) (uintptr, error) {
	bus, err := systemBus()
	if err != nil {
		return 0, err
	}
	params := portalVariant(signature, args)
	if params == 0 {
		return 0, errors.New("invalid D-Bus arguments " + args)
	}
	defer gVariantUnref(params)
	var gerr uintptr
	reply := gDBusConnectionCallSync(bus, cstr(name), cstr(path), cstr(iface), cstr(method), params, 0, 0, timeout, 0, &gerr)
	if gerr != 0 {
		defer gErrorFree(gerr)
		return 0, errors.New(goString((*gError)(cPointer(gerr)).message))
	}
	return reply, nil
}

// polkitCall is systemCall to polkit's authority, failing with errPolkitMissing where none runs or can start.
func polkitCall(method, signature, args string, timeout int32) (uintptr, error) {
	reply, err := systemCall(polkitName, polkitPath, polkitIface, method, signature, args, timeout)
	if err != nil && (strings.Contains(err.Error(), "org.freedesktop.DBus.Error.ServiceUnknown") || strings.Contains(err.Error(), "org.freedesktop.DBus.Error.NameHasNoOwner")) {
		return 0, errPolkitMissing
	}
	return reply, err
}

// polkitAnswer is polkit's AuthorizationResult: authorized; a challenge, which the user has yet to pass and an interactive check answers too when no authentication agent could ask them; or refused, dismissed when the user closed the dialog.
type polkitAnswer struct{ authorized, challenge, dismissed bool }

// polkitCheck asks polkit whether subject, in GVariant's text form, may do action. It passes no details: polkit refuses a check that has any from anyone but root and the action's owners, so that no app can have the dialog say what it likes (polkit_backend_interactive_authority_check_authorization).
func polkitCheck(subject, action string, flags uint64, cancellation string, timeout int32) (polkitAnswer, error) {
	args := "(" + subject + ", " + portalQuote(action) + ", @a{ss} {}, uint32 " + strconv.FormatUint(flags, 10) + ", " + portalQuote(cancellation) + ")"
	reply, err := polkitCall("CheckAuthorization", "((sa{sv})sa{ss}us)", args, timeout)
	if err != nil {
		return polkitAnswer{}, err
	}
	defer gVariantUnref(reply)
	result := gVariantGetChildValue(reply, 0)
	defer gVariantUnref(result)
	flag := func(i uintptr) bool {
		v := gVariantGetChildValue(result, i)
		defer gVariantUnref(v)
		return gVariantGetBool(v) != 0
	}
	details := gVariantGetChildValue(result, 2)
	defer gVariantUnref(details)
	return polkitAnswer{authorized: flag(0), challenge: flag(1), dismissed: portalLookupText(details, "polkit.dismissed") != ""}, nil
}

// loginSession is the ID of the logind session polkit finds this process in: logind's "auto" session is the caller's, else its user's display session, the one polkit falls back to as well.
func loginSession() (string, error) {
	reply, err := systemCall("org.freedesktop.login1", "/org/freedesktop/login1/session/auto", propertiesIF, "Get", "(ss)", "('org.freedesktop.login1.Session', 'Id')", systemCallTimeout)
	if err != nil {
		return "", err
	}
	defer gVariantUnref(reply)
	id := portalTupleText(reply, 0)
	if id == "" {
		return "", errors.New("logind's session ID is not a string")
	}
	return id, nil
}

// probePolkitAgent registers an authentication agent for session and unregisters it at once, as polkit has no way to ask whether one runs but refuses a session's second, with polkitAgentRuns' error (polkit_backend_interactive_authority_register_authentication_agent). nil says that none runs.
func probePolkitAgent(session string) error {
	const agentPath = "/dev/nsgo/UpdaterAgentProbe"
	subject := "('unix-session', {'session-id': <" + portalQuote(session) + ">})"
	reply, err := polkitCall("RegisterAuthenticationAgent", "((sa{sv})ss)", "("+subject+", 'C', '"+agentPath+"')", systemCallTimeout)
	if err != nil {
		return err
	}
	gVariantUnref(reply)
	if reply, err := polkitCall("UnregisterAuthenticationAgent", "((sa{sv})s)", "("+subject+", '"+agentPath+"')", systemCallTimeout); err == nil {
		gVariantUnref(reply)
	}
	return nil
}

// polkitAgentRuns reports whether err, probePolkitAgent's, says that an agent runs. polkit does not translate its errors.
func polkitAgentRuns(err error) bool {
	return err != nil && strings.Contains(err.Error(), "An authentication agent already exists")
}
