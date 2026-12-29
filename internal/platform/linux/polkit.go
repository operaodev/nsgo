//go:build linux && !android && !nsgo_steam && !nsgo_noupdates

package linux

import (
	"errors"
	"os"
	"strconv"
)

// A Debian or Arch package installs through pkexec, which asks polkit for administrator rights, and polkit asks the user through the authentication agent of their session: GNOME Shell's, KDE's, or one a window manager starts. A container, WSL or a bare window manager may run none, and pkexec then fails only once the package downloaded, with "No authentication agent found". elevationReady finds that out before a check offers the package and before an install runs pkexec, so the app offers the release's page instead.

var (
	errNoPolkit      = errors.New("updater: polkit is not running, so the package cannot be installed with administrator rights")
	errNotPermitted  = errors.New("updater: polkit does not let this user install packages with administrator rights")
	errNoPolkitAgent = errors.New("updater: no polkit authentication agent runs in this session to ask for administrator rights")
)

// polkitAuthority is what elevationReady asks: authorize whether polkit lets this process run pkexec without asking (authorized) or after asking (challenge), failing with errNoPolkit where no polkit runs, session the logind session polkit finds this process in, and register whether an authentication agent may register for that session, unregistering at once, which polkit refuses with "already exists" while one runs.
type polkitAuthority struct {
	authorize func() (authorized, challenge bool, err error)
	session   func() (string, error)
	register  func(session string) error
}

// elevationReady reports why pkexec cannot get administrator rights for this process, nil when it can or when that cannot be told, as pkexec then reports it itself.
var elevationReady = func() error { return polkitReady(systemPolkit()) }

// polkitReady reports what keeps pkexec from asking a, nil when nothing does or it cannot tell.
func polkitReady(a polkitAuthority) error {
	authorized, challenge, err := a.authorize()
	switch {
	case errors.Is(err, errNoPolkit):
		return errNoPolkit
	case err != nil:
		return nil
	case authorized:
		return nil
	case !challenge:
		return errNotPermitted
	}
	session, err := a.session()
	if err != nil || session == "" {
		return nil
	}
	if err := a.register(session); err != nil {
		// "An authentication agent already exists for the given subject" is the answer while an agent runs; any other refusal leaves it to pkexec.
		return nil
	}
	return errNoPolkitAgent
}

// systemPolkit asks polkit and logind on the system bus; a process that loaded no GLib, or reaches no system bus, finds no polkit.
func systemPolkit() polkitAuthority {
	subject := "('unix-process', {'pid': <uint32 " + strconv.Itoa(os.Getpid()) + ">, 'start-time': <uint64 0>})"
	return polkitAuthority{
		authorize: func() (bool, bool, error) {
			answer, err := polkitCheck(subject, "org.freedesktop.policykit.exec", 0, "", systemCallTimeout)
			if errors.Is(err, errPolkitMissing) {
				err = errNoPolkit
			}
			return answer.authorized, answer.challenge, err
		},
		session:  loginSession,
		register: probePolkitAgent,
	}
}
