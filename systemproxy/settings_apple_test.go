//go:build darwin

package systemproxy

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// settingsOf makes a CFDictionary like CFNetworkCopySystemProxySettings' from the entries of a property list, so that no test touches the machine's settings.
func settingsOf(t *testing.T, entries string) uintptr {
	t.Helper()
	if err := loadCF(); err != nil {
		t.Fatal(err)
	}
	var (
		dataCreate func(allocator uintptr, bytes *byte, length int) uintptr
		listCreate func(allocator, data uintptr, options uint, format *int, err *uintptr) uintptr
	)
	purego.RegisterLibFunc(&dataCreate, purego.RTLD_DEFAULT, "CFDataCreate")
	purego.RegisterLibFunc(&listCreate, purego.RTLD_DEFAULT, "CFPropertyListCreateWithData")
	list := []byte(`<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict>` + entries + `</dict></plist>`)
	data := dataCreate(0, unsafe.SliceData(list), len(list))
	defer cf.release(data)
	settings := listCreate(0, data, 0, nil, nil)
	if settings == 0 {
		t.Fatalf("no property list: %s", list)
	}
	t.Cleanup(func() { cf.release(settings) })
	return settings
}

func checkProxies(t *testing.T, settings uintptr, target string, want ...string) {
	t.Helper()
	if got, err := proxiesIn(t.Context(), settings, target); err != nil || !slices.Equal(got, want) {
		t.Errorf("%s: %q, %v, want %q", target, got, err, want)
	}
}

const manual = `<key>HTTPEnable</key><integer>1</integer><key>HTTPProxy</key><string>web.example</string><key>HTTPPort</key><integer>8080</integer>
<key>HTTPSEnable</key><integer>1</integer><key>HTTPSProxy</key><string>secure.example</string><key>HTTPSPort</key><integer>8443</integer>`

func TestManualSettings(t *testing.T) {
	settings := settingsOf(t, manual+`<key>ExceptionsList</key><array><string>*.direct.example</string><string>192.168.0.0/16</string></array>`)
	checkProxies(t, settings, "http://api.example.com/", "http://web.example:8080")
	checkProxies(t, settings, "https://api.example.com/", "http://secure.example:8443")
	checkProxies(t, settings, "https://api.direct.example/", direct)
	checkProxies(t, settings, "http://192.168.3.4/", direct)
	checkProxies(t, settingsOf(t, ""), "https://api.example.com/", direct)
	checkProxies(t, settingsOf(t, `<key>SOCKSEnable</key><integer>1</integer><key>SOCKSProxy</key><string>socks.example</string><key>SOCKSPort</key><integer>1080</integer>`),
		"https://api.example.com/", "socks5://socks.example:1080")
}

const pacText = `function FindProxyForURL(url, host) {
	if (host == "throws.example") throw "no";
	if (shExpMatch(host, "*.direct.example")) return "DIRECT";
	if (host == "socks.example") return "SOCKS socks.example:1080";
	return "PROXY " + (url.indexOf("private") >= 0 ? "leak" : "pac") + ".example:3128; DIRECT";
}`

func TestPACFile(t *testing.T) {
	var fetched atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proxy.pac" {
			http.NotFound(w, r)
			return
		}
		fetched.Add(1)
		w.Header().Set("Content-Type", "application/x-ns-proxy-autoconfig")
		io.WriteString(w, pacText)
	}))
	defer server.Close()
	pac := func(path string) string {
		return `<key>ProxyAutoConfigEnable</key><integer>1</integer><key>ProxyAutoConfigURLString</key><string>` + server.URL + path + `</string>`
	}
	settings := settingsOf(t, pac("/proxy.pac"))
	for range 3 {
		checkProxies(t, settings, "https://api.example.com/", "http://pac.example:3128", direct)
	}
	checkProxies(t, settings, "http://www.direct.example/", direct)
	checkProxies(t, settings, "https://socks.example/", "socks5://socks.example:1080")
	if n := fetched.Load(); n > 3 {
		t.Errorf("the PAC file was fetched %d times for 3 URLs", n)
	}

	missing := settingsOf(t, pac("/missing.pac"))
	if got, err := proxiesIn(t.Context(), missing, "https://api.example.com/"); err == nil {
		t.Errorf("a missing PAC file: %q", got)
	}
	if got, err := proxiesIn(t.Context(), settings, "https://throws.example/"); err == nil {
		t.Errorf("a PAC file that throws: %q", got)
	}
	checkProxies(t, settingsOf(t, pac("/missing.pac")+manual), "https://api.example.com/", "http://secure.example:8443")

	checkProxies(t, settingsOf(t, `<key>ProxyAutoConfigEnable</key><integer>1</integer><key>ProxyAutoConfigJavaScript</key><string><![CDATA[`+pacText+`]]></string>`),
		"https://api.example.com/", "http://pac.example:3128", direct)
}

// TestSlowPACFile has a PAC file's server never answer: the first request waits its time, the next none.
func TestSlowPACFile(t *testing.T) {
	waitAtMost(t, 300*time.Millisecond)
	ended := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-ended }))
	defer server.Close()
	defer close(ended)
	settings := settingsOf(t, `<key>ProxyAutoConfigEnable</key><integer>1</integer><key>ProxyAutoConfigURLString</key><string>`+server.URL+`/slow.pac</string>`)
	start := time.Now()
	if got, err := proxiesIn(t.Context(), settings, "https://api.example.com/"); err == nil {
		t.Errorf("a PAC file that never comes: %q", got)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("it held the request for %v", took)
	}
	start = time.Now()
	if got, err := proxiesIn(t.Context(), settings, "https://other.example.com/"); err == nil || time.Since(start) > 200*time.Millisecond {
		t.Errorf("the next host: %q, %v after %v", got, err, time.Since(start))
	}
	<-pacFiles.runs[[2]string{server.URL + "/slow.pac", "https://api.example.com/"}].done
}

// TestSystemSettings reads the machine's own settings, whatever they are.
func TestSystemSettings(t *testing.T) {
	if _, err := settingsProxies(t.Context(), "https://api.example.com/"); err != nil {
		t.Logf("the machine's settings: %v", err)
	}
	if err := loadCF(); err != nil {
		t.Fatal(err)
	}
}
