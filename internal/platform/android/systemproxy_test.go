//go:build android || nsgoandroidhost

package android

import (
	"bufio"
	"os"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// TestSystemProxyRequest checks the request package systemproxy's host sends the runtime, its replies, and the direct connection where no runtime takes it.
func TestSystemProxyRequest(t *testing.T) {
	old := systemProxies.surface.Load()
	t.Cleanup(func() { systemProxies.surface.Store(old) })
	systemProxies.surface.Store(nil)
	host := driver.SystemProxyHost
	if got, err := host.SystemProxies(t.Context(), "https://api.example.com/"); len(got) != 0 || err != nil {
		t.Errorf("before a runtime connects: %q, %v", got, err)
	}

	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer pr.Close()
	defer pw.Close()
	s := &surface{out: pw}
	s.extendedMessages.Store(true)
	s.protocolFeatures.Store(featSystemProxy)
	systemProxies.surface.Store(s)
	proxies := []string{"http://proxy.example:8080", "direct://"}
	go func() {
		in := bufio.NewReader(pr)
		for _, failure := range []string{"", "java.lang.IllegalArgumentException"} {
			kind, payload, err := readMessage(in)
			if err != nil || kind != msgExtended || payload[0] != extSystemProxy {
				t.Errorf("request: kind %d, %v", kind, err)
				return
			}
			rd := reader{buf: payload[1:]}
			var w writer
			w.u32(rd.u32())
			if url := rd.str(); url != "https://api.example.com/" {
				t.Errorf("asked for %q", url)
			}
			w.str(failure)
			if failure != "" {
				w.u32(0)
			} else {
				w.u32(uint32(len(proxies)))
				for _, proxy := range proxies {
					w.str(proxy)
				}
			}
			deliverSystemProxy(w.buf)
		}
	}()
	if got, err := host.SystemProxies(t.Context(), "https://api.example.com/"); !slices.Equal(got, proxies) || err != nil {
		t.Errorf("answer %q, %v, want %q", got, err, proxies)
	}
	if got, err := host.SystemProxies(t.Context(), "https://api.example.com/"); len(got) != 0 || err == nil {
		t.Errorf("a selector that fails: %q, %v", got, err)
	}
}
