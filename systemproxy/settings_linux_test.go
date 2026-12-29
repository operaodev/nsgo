//go:build linux && !android

package systemproxy

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ebitengine/purego"
)

// TestGNOMESettings runs itself with GNOME's proxy settings in a key file of its own, which GSettings reads in place of the user's: set by hand, with exceptions, changed while it runs, and by a PAC file.
func TestGNOMESettings(t *testing.T) {
	const child = "NSGO_TEST_PROXY_SETTINGS"
	if os.Getenv(child) == "" {
		dir := t.TempDir()
		args := []string{os.Args[0], "-test.run=^TestGNOMESettings$", "-test.v"}
		// GNOME's resolver leaves PAC files to a D-Bus service.
		if session, err := exec.LookPath("dbus-run-session"); err == nil {
			args = append([]string{session, "--"}, args...)
		}
		cmd := exec.CommandContext(t.Context(), args[0], args[1:]...)
		cmd.Env = append(os.Environ(), child+"=1", "XDG_CONFIG_HOME="+dir, "HOME="+dir, "XDG_CURRENT_DESKTOP=GNOME", "GSETTINGS_BACKEND=keyfile",
			"HTTP_PROXY=", "HTTPS_PROXY=", "http_proxy=", "https_proxy=", "no_proxy=", "NO_PROXY=", "all_proxy=", "ALL_PROXY=")
		out, err := cmd.CombinedOutput()
		t.Logf("%s", out)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(out), "--- SKIP") {
			t.Skip("no GNOME proxy settings here")
		}
		return
	}
	write := func(entries string) {
		path := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "glib-2.0", "settings", "keyfile")
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(entries), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	manual := func(host string) string {
		return "[system/proxy]\nmode='manual'\nignore-hosts=['*.direct.example']\n[system/proxy/http]\nhost='" + host + "'\nport=8080\n[system/proxy/https]\nhost='secure.example'\nport=8443\n"
	}
	write(manual("web.example"))
	if err := loadGIO(); err != nil {
		t.Skip(err)
	}
	ask := func(target string) []string {
		got, err := settingsProxies(t.Context(), target)
		if err != nil {
			t.Errorf("%s: %v", target, err)
		}
		return got
	}
	got := ask("http://api.example.com/")
	if slices.Equal(got, []string{direct}) {
		t.Skip("GIO has no module that reads GNOME's settings")
	}
	if !slices.Equal(got, []string{"http://web.example:8080"}) {
		t.Errorf("by hand: %q", got)
	}
	if got := ask("https://api.example.com/"); !slices.Equal(got, []string{"http://secure.example:8443"}) {
		t.Errorf("by hand, https: %q", got)
	}
	if got := ask("https://api.direct.example/"); !slices.Equal(got, []string{direct}) {
		t.Errorf("an exception: %q", got)
	}

	// The app's GTK loop runs the main context the settings' changes arrive in.
	var iterate func(context uintptr, block bool) bool
	purego.RegisterLibFunc(&iterate, purego.RTLD_DEFAULT, "g_main_context_iteration")
	becomes := func(target string, want ...string) {
		t.Helper()
		var got []string
		for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			for iterate(0, false) {
			}
			if got = ask(target); slices.Equal(got, want) {
				return
			}
		}
		t.Errorf("%s after a change: %q, want %q", target, got, want)
	}
	write(manual("other.example"))
	becomes("http://api.example.com/", "http://other.example:8080")

	pac := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ns-proxy-autoconfig")
		io.WriteString(w, `function FindProxyForURL(url, host) { return shExpMatch(host, "*.direct.example") ? "DIRECT" : "PROXY pac.example:3128"; }`)
	}))
	defer pac.Close()
	if _, err := exec.LookPath("dbus-run-session"); err != nil {
		t.Log("no dbus-run-session: the PAC file is left out")
		return
	}
	write("[system/proxy]\nmode='auto'\nautoconfig-url='" + pac.URL + "/proxy.pac'\n")
	becomes("http://api.example.com/", "http://pac.example:3128")
	if got := ask("https://api.direct.example/"); !slices.Equal(got, []string{direct}) {
		t.Errorf("DIRECT by the PAC file: %q", got)
	}
}
