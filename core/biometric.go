package core

import "github.com/nsgo-dev/nsgo/internal/driver"

// BiometricKind says which enrolled biometric or user-verification method the
// system can use.
type BiometricKind uint8

const (
	BiometricNone BiometricKind = iota
	BiometricFace
	BiometricFingerprint
	// BiometricWindowsHello reports that Windows Hello user verification is
	// available. Windows does not distinguish which factor the user configured,
	// and AuthenticateBiometric accepts any configured Windows Hello method
	// (face, fingerprint, or Windows Hello PIN).
	BiometricWindowsHello
)

// BiometricResult is the result of AuthenticateBiometric or AuthenticateUser.
type BiometricResult uint8

const (
	BiometricSuccess BiometricResult = iota + 1
	BiometricFailure
	BiometricCancelled
	BiometricUnavailable
	// BiometricLockedOut reports that biometric verification is locked after
	// too many failed attempts. Call AuthenticateUser with
	// AllowDeviceCredential to let the user unlock with the device credential.
	BiometricLockedOut
)

// UserAuthOptions configures Scope.AuthenticateUser.
type UserAuthOptions struct {
	// AllowDeviceCredential permits falling back to the device credential (passcode, PIN, pattern, or Mac or Linux login password) when biometrics are unavailable, not enrolled, or locked out. Linux authenticates only with it, as its system chooses between a fingerprint and the password.
	AllowDeviceCredential bool
}

// BiometricAvailability answers whether an enrolled biometric or Windows Hello user verification is available, and which kind it is. It does not show a system prompt. On Linux an enrolled fingerprint is for AuthenticateUser with AllowDeviceCredential alone, as AuthenticateBiometric is unavailable there.
func (cx *Scope) BiometricAvailability(done func(BiometricKind)) {
	if done == nil {
		return
	}
	if t := cx.tree(); t != nil && !cx.denied(serviceBiometrics, "") {
		enableService(t, driver.BiometricEnabler.EnableBiometric)
		t.request(cx, driver.MountItem{Kind: driver.ItemBiometricAvailability}, func(ev driver.Event) {
			done(BiometricKind(ev.Index))
		})
		return
	}
	done(BiometricNone)
}

// DeviceCredentialAvailable answers whether a device credential (passcode, PIN, pattern, Mac or Linux login password, or Windows Hello) is configured and can be used with AuthenticateUser. It does not show a system prompt. On Linux it is for an app installed by the Debian or Arch package nsgo builds, in a desktop session that runs a polkit authentication agent.
func (cx *Scope) DeviceCredentialAvailable(done func(bool)) {
	if done == nil {
		return
	}
	if t := cx.tree(); t != nil && !cx.denied(serviceBiometrics, "") {
		enableService(t, driver.BiometricEnabler.EnableBiometric)
		t.request(cx, driver.MountItem{Kind: driver.ItemBiometricAvailability, On: true}, func(ev driver.Event) {
			done(ev.Index != 0)
		})
		return
	}
	done(false)
}

// AuthenticateBiometric asks the user to authenticate with reason, which the prompt shows and must not be empty: an empty one answers BiometricFailure without a prompt. On macOS, iOS, Android and HarmonyOS it uses biometrics alone and never falls back to a device passcode; on Windows (BiometricWindowsHello), Windows Hello accepts whichever method the user configured (face, fingerprint, or Windows Hello PIN). On Linux, where the system falls back to the password by itself, it answers BiometricUnavailable. Use AuthenticateUser with AllowDeviceCredential when device-credential fallback is wanted.
func (cx *Scope) AuthenticateBiometric(reason string, done func(BiometricResult)) {
	cx.AuthenticateUser(reason, UserAuthOptions{}, done)
}

// AuthenticateUser asks the user to verify their identity with reason, which the prompt shows and must not be empty: an empty one answers BiometricFailure without a prompt. When opts.AllowDeviceCredential is true, the system falls back to the device credential (iOS passcode, Mac login password, Android PIN/pattern/password, Windows Hello PIN, or Linux login password) when biometrics are unavailable, not enrolled, or locked out. Linux's dialog shows the app's name and not reason, which the app shows itself.
func (cx *Scope) AuthenticateUser(reason string, opts UserAuthOptions, done func(BiometricResult)) {
	answer := func(result BiometricResult) {
		if done != nil {
			done(result)
		}
	}
	if reason == "" {
		// LocalAuthentication throws on an empty reason, which would end the app.
		answer(BiometricFailure)
		return
	}
	if t := cx.tree(); t != nil && !cx.denied(serviceBiometrics, "") {
		enableService(t, driver.BiometricEnabler.EnableBiometric)
		t.request(cx, driver.MountItem{
			Kind:  driver.ItemBiometricAuthenticate,
			Value: reason,
			On:    opts.AllowDeviceCredential,
		}, func(ev driver.Event) {
			answer(BiometricResult(ev.Index))
		})
		return
	}
	answer(BiometricUnavailable)
}
