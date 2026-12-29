package systemproxy

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func setProxies(t *testing.T, fn driver.SystemProxies) {
	driver.SetTestSystemProxies(fn)
	t.Cleanup(func() { driver.SetTestSystemProxies(nil) })
}

func needsListener(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("a browser has no listener")
	}
}

// TestRequestsFollowTheSettings sends real requests with ForRequest as the transport's Proxy: through the proxy the settings give, with its password, directly once they change, and always directly to a loopback address.
func TestRequestsFollowTheSettings(t *testing.T) {
	needsListener(t)
	var seen []string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.String()+" "+r.Header.Get("Proxy-Authorization"))
		io.WriteString(w, "by proxy")
	}))
	defer proxy.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "directly") }))
	defer origin.Close()

	answer := []string{strings.Replace(proxy.URL, "http://", "http://user:secret@", 1), direct}
	setProxies(t, func(context.Context, string) ([]string, error) { return answer, nil })
	transport := &http.Transport{Proxy: ForRequest}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport}
	get := func(url string) (string, error) {
		response, err := client.Get(url)
		if err != nil {
			return "", err
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		return string(body), err
	}
	if body, err := get("http://api.example.invalid/items?q=1"); err != nil || body != "by proxy" {
		t.Fatalf("with a proxy: %q, %v", body, err)
	}
	if want := []string{"http://api.example.invalid/items?q=1 Basic " + base64.StdEncoding.EncodeToString([]byte("user:secret"))}; !slices.Equal(seen, want) {
		t.Errorf("the proxy saw %q, want %q", seen, want)
	}
	if body, err := get(origin.URL); err != nil || body != "directly" {
		t.Errorf("a loopback address: %q, %v", body, err)
	}
	answer = []string{direct}
	if body, err := get("http://api.example.invalid/"); err == nil {
		t.Errorf("after the settings changed: %q through the old proxy", body)
	}
}

func TestForRequest(t *testing.T) {
	request := func(ctx context.Context, url string) *http.Request {
		r, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	setProxies(t, func(ctx context.Context, target string) ([]string, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return nil, errors.New("the PAC file failed")
	})
	if proxy, err := ForRequest(request(t.Context(), "https://api.example.com/")); proxy != nil || err != nil {
		t.Errorf("settings that fail: %v, %v, want a direct connection", proxy, err)
	}
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	if proxy, err := ForRequest(request(ended, "https://api.example.com/")); proxy != nil || !errors.Is(err, context.Canceled) {
		t.Errorf("an ended request: %v, %v", proxy, err)
	}
}

func TestTargetURL(t *testing.T) {
	for _, test := range []struct {
		url, want string
	}{
		{"https://user:secret@api.example.com/private?token=1#part", "https://api.example.com/"},
		{"https://api.example.com:8443", "https://api.example.com:8443/"},
		{"http://user:secret@api.example.com/a%2Fb?q=1#part", "http://api.example.com/a%2Fb?q=1"},
		{"http://api.example.com", "http://api.example.com/"},
		{"https://bücher.example/", "https://xn--bcher-kva.example/"},
		{"https://[2001:db8::1]/", "https://[2001:db8::1]/"},
		{"https://[2001:db8::1]:8443/", "https://[2001:db8::1]:8443/"},
		{"http://localhost:8080/", ""},
		{"http://app.localhost/", ""},
		{"http://127.0.0.2/", ""},
		{"http://[::1]:80/", ""},
		{"ftp://example.com/", ""},
	} {
		u, err := url.Parse(test.url)
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := targetURL(u); got != test.want || ok != (test.want != "") {
			t.Errorf("targetURL(%s) = %q, %v, want %q", test.url, got, ok, test.want)
		}
	}
}

func TestFirst(t *testing.T) {
	for _, test := range []struct {
		proxies []string
		want    string
		fails   bool
	}{
		{nil, "", false},
		{[]string{direct, "http://proxy.example:80"}, "", false},
		{[]string{"HTTP://proxy.example:8080", direct}, "http://proxy.example:8080", false},
		{[]string{"https://proxy.example:8443"}, "https://proxy.example:8443", false},
		{[]string{"socks://proxy.example:1080"}, "socks5://proxy.example:1080", false},
		{[]string{"socks4://old.example:1080", "socks5://proxy.example:1080"}, "socks5://proxy.example:1080", false},
		{[]string{"socks4://user:secret@old.example:1080", "http://user:secret@[bad"}, "", true},
	} {
		got, err := first(test.proxies)
		if (err != nil) != test.fails || test.want == "" && got != nil || test.want != "" && (got == nil || got.String() != test.want) {
			t.Errorf("first(%q) = %v, %v", test.proxies, got, err)
		}
		if err != nil && strings.Contains(err.Error(), "secret") {
			t.Errorf("the error holds a password: %v", err)
		}
	}
	if got := proxyURL("http", "2001:db8::1", 8080, "user", "p@ss"); got != "http://user:p%40ss@[2001:db8::1]:8080" {
		t.Errorf("proxyURL = %s", got)
	}
}

// TestEnvironmentWins runs itself with HTTPS_PROXY set, which net/http reads once in a process.
func TestEnvironmentWins(t *testing.T) {
	if !readsEnvironment || runtime.GOOS == "js" {
		t.Skip("the environment holds no proxy on " + runtime.GOOS)
	}
	if os.Getenv("NSGO_TEST_ENVIRONMENT_PROXY") == "" {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestEnvironmentWins$", "-test.v")
		cmd.Env = append(os.Environ(), "NSGO_TEST_ENVIRONMENT_PROXY=1", "HTTPS_PROXY=http://env.example:3128", "NO_PROXY=direct.example")
		if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), "--- PASS: TestEnvironmentWins") {
			t.Fatalf("%v\n%s", err, out)
		}
		return
	}
	for target, want := range map[string]string{"https://api.example.com/": "http://env.example:3128", "https://direct.example/": ""} {
		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, target, nil)
		if err != nil {
			t.Fatal(err)
		}
		got, err := ForRequest(request)
		if err != nil || want == "" && got != nil || want != "" && (got == nil || got.String() != want) {
			t.Errorf("%s: %v, %v, want %q", target, got, err, want)
		}
	}
}
