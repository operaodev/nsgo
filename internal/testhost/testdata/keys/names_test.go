package keys_test

import (
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// keyNames are the keys core.NormalizeKey names by a word, and a US keyboard's keys of one character.
func keyNames() []string {
	names := strings.Fields("enter escape tab space backspace delete insert up down left right home end pageup pagedown printscreen")
	for n := range 24 {
		names = append(names, "f"+strconv.Itoa(n+1))
	}
	for _, c := range "abcdefghijklmnopqrstuvwxyz0123456789`-=[]\\;',./+" {
		names = append(names, string(c))
	}
	return names
}

// absentKeys are the keys no binding takes on the target.
func absentKeys() []string {
	switch nsgotest.Target() {
	case "macos":
		// A Mac's Print Screen is its F13, its function keys end at F20, and its input source names the punctuation, as Pinyin does "," as "，".
		return strings.Fields("printscreen f21 f22 f23 f24 ` - = [ ] \\ ; ' , . /")
	case "android":
		return []string{"printscreen"} // the system's screenshot
	case "linux", "windows":
		return []string{"f11"} // toggles full screen
	}
	return nil
}

// Every key a binding can name fires it when Key presses it, alone and in a chord, on every target (#6685).
func TestKeyPressesEveryNamedKey(t *testing.T) {
	names := keyNames()
	var mu sync.Mutex
	var fired []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		for _, name := range names {
			for _, key := range []string{name, "ctrl+alt+" + name} {
				cx.OnKeyWith(key, core.KeyOptions{When: core.KeyAlways}, func() {
					mu.Lock()
					defer mu.Unlock()
					fired = append(fired, key)
				})
			}
		}
		return core.View{TestID: "pad", Style: core.Style{Width: core.Pt(200), Height: core.Pt(40)}}
	}, nsgotest.Size(300, 120))
	absent := absentKeys()
	for _, name := range names {
		if slices.Contains(absent, name) {
			continue
		}
		for _, key := range []string{name, "ctrl+alt+" + name} {
			app.Key(key)
			mu.Lock()
			if !slices.Equal(fired, []string{key}) {
				t.Errorf("Key(%q) fired %q", key, fired)
			}
			fired = nil
			mu.Unlock()
		}
	}
}
