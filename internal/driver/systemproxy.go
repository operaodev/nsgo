package driver

import (
	"context"
	"sync/atomic"
)

// SystemProxies answers with the proxies the system's settings give for a URL, in the order to try them, each a URL such as "http://proxy.example.com:8080" or "socks5://proxy.example.com:1080", with "direct://" for none. An empty answer is a direct connection.
type SystemProxies func(ctx context.Context, url string) ([]string, error)

// SystemProxyHost is where package systemproxy asks for the system's proxies when the Go process cannot itself, nil elsewhere: the Android backend's, whose runtime has ProxySelector. It is an interface so that an app without the package links none of it.
var SystemProxyHost interface {
	SystemProxies(ctx context.Context, url string) ([]string, error)
}

var testSystemProxies atomic.Pointer[SystemProxies]

// SetTestSystemProxies is nsgotest's: package systemproxy asks fn in place of the system and the environment, and them again once fn is nil.
func SetTestSystemProxies(fn SystemProxies) {
	if fn == nil {
		testSystemProxies.Store(nil)
		return
	}
	testSystemProxies.Store(&fn)
}

// TestSystemProxies is what SetTestSystemProxies set, or nil.
func TestSystemProxies() SystemProxies {
	if fn := testSystemProxies.Load(); fn != nil {
		return *fn
	}
	return nil
}
