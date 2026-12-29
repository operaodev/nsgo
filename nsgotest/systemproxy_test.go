package nsgotest_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/systemproxy"
)

// TestSystemProxy changes what the system answers while the app runs, over a proxy the machine's environment names.
func TestSystemProxy(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://env.example:3128")
	proxy := &url.URL{Scheme: "http", Host: "proxy.example:8080"}
	ask := func(target string) *url.URL {
		t.Helper()
		request, err := http.NewRequest(http.MethodGet, target, nil)
		if err != nil {
			t.Fatal(err)
		}
		got, err := systemproxy.ForRequest(request)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	t.Run("app", func(t *testing.T) {
		nsgotest.Start(t, func(*core.Scope) core.Node { return core.Text{Content: "Hi"} }, nsgotest.SystemProxy(func(target *url.URL) *url.URL {
			if target.Hostname() == "direct.example" {
				return nil
			}
			return proxy
		}))
		if got := ask("https://api.example.com/"); got == nil || *got != *proxy {
			t.Errorf("the system's proxy is %v, want %v", got, proxy)
		}
		if got := ask("https://direct.example/"); got != nil {
			t.Errorf("an exception goes through %v", got)
		}
		proxy = &url.URL{Scheme: "socks5", Host: "other.example:1080"}
		if got := ask("https://api.example.com/"); got == nil || *got != *proxy {
			t.Errorf("after a change it is %v, want %v", got, proxy)
		}
	})
}
