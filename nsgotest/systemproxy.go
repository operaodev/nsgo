package nsgotest

import (
	"context"
	"net/url"
	"sync/atomic"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// SystemProxy has answer stand for the system's proxy settings, headless and on a target, where package systemproxy asks for the proxy of target: it returns the proxy's URL, such as one of an httptest.Server, or nil for a direct connection. systemproxy.ForRequest then reads neither the machine's settings nor its environment, and still goes to localhost and loopback addresses directly.
//
// It is called for each request, from any goroutine, so a test changes the settings by what answer returns next. The settings are one per process, so tests with SystemProxy cannot run in parallel.
func SystemProxy(answer func(target *url.URL) *url.URL) Option {
	return func(a *App) { a.systemProxy = answer }
}

var systemProxyInUse atomic.Bool

func connectSystemProxy(t testing.TB, answer func(target *url.URL) *url.URL) {
	t.Helper()
	if !systemProxyInUse.CompareAndSwap(false, true) {
		t.Fatal("nsgotest: another app's SystemProxy is in use; tests with one cannot run in parallel")
		return
	}
	driver.SetTestSystemProxies(func(_ context.Context, target string) ([]string, error) {
		u, err := url.Parse(target)
		if err != nil {
			return nil, err
		}
		if proxy := answer(u); proxy != nil {
			return []string{proxy.String()}, nil
		}
		return nil, nil
	})
	t.Cleanup(func() {
		driver.SetTestSystemProxies(nil)
		systemProxyInUse.Store(false)
	})
}
