//go:build windows

package systemproxy

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
	"unsafe"
)

// TestWinHTTPLayouts holds the structures to winhttp.h's.
func TestWinHTTPLayouts(t *testing.T) {
	word := unsafe.Sizeof(uintptr(0))
	for name, sizes := range map[string][2]uintptr{
		"WINHTTP_CURRENT_USER_IE_PROXY_CONFIG": {unsafe.Sizeof(ieProxyConfig{}), 4 * word},
		"WINHTTP_AUTOPROXY_OPTIONS":            {unsafe.Sizeof(autoProxyOptions{}), 16 + 2*word},
		"WINHTTP_PROXY_RESULT":                 {unsafe.Sizeof(proxyResult{}), 2 * word},
		"WINHTTP_PROXY_RESULT_ENTRY":           {unsafe.Sizeof(proxyResultEntry{}), map[uintptr]uintptr{4: 20, 8: 32}[word]},
		"WINHTTP_ASYNC_RESULT":                 {unsafe.Sizeof(asyncResult{}), 2 * word},
	} {
		if sizes[0] != sizes[1] {
			t.Errorf("%s takes %d bytes, not %d", name, sizes[0], sizes[1])
		}
	}
}

func TestPACFile(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proxy.pac" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/x-ns-proxy-autoconfig")
		io.WriteString(w, `function FindProxyForURL(url, host) { return shExpMatch(host, "*.direct.example") ? "DIRECT" : "PROXY pac.example:3128; DIRECT"; }`)
	}))
	defer server.Close()
	for target, want := range map[string][]string{
		"https://api.example.com/":    {"http://pac.example:3128", direct},
		"https://api.direct.example/": {direct},
	} {
		if got, err := runScript(server.URL+"/proxy.pac", target); err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: %q, %v, want %q", target, got, err, want)
		}
	}
	if got, err := runScript(server.URL+"/missing.pac", "https://api.example.com/"); !errors.Is(err, errNoScript) {
		t.Errorf("a missing PAC file: %q, %v", got, err)
	}
}

func TestSlowPACFile(t *testing.T) {
	waitAtMost(t, 300*time.Millisecond)
	ended := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-ended }))
	defer server.Close()
	defer close(ended)
	start := time.Now()
	if got, err := runScript(server.URL+"/slow.pac", "https://api.example.com/"); !errors.Is(err, errSlow) {
		t.Errorf("a PAC file that never comes: %q, %v", got, err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("it took %v", took)
	}
}

// TestSystemSettings reads the machine's own settings, whatever they are.
func TestSystemSettings(t *testing.T) {
	if got, err := settingsProxies(t.Context(), "https://api.example.com/"); err != nil {
		t.Logf("the machine's settings: %q, %v", got, err)
	}
}
