//go:build nsgo_nowoff

package driver

import "errors"

// errNoWOFF says why this build cannot read a WOFF font and what brings the decoder back.
var errNoWOFF = errors.New("font: this build has no WOFF or WOFF2 decoder: nsgo build leaves it out when resources/ holds no WOFF font and no package of the app names RegisterFont; ship the font in resources/, name RegisterFont in the app's Go code, or use a TrueType or OpenType font")

// SetWOFF2Dictionary does nothing: this build has no decoder to use the dictionary.
func SetWOFF2Dictionary([]byte) {}

func decodeWOFFData([]byte) ([]byte, error) { return nil, errNoWOFF }
