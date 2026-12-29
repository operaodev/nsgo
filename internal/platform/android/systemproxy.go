//go:build android || nsgoandroidhost

package android

import (
	"context"
	"errors"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// systemProxyHost answers package systemproxy from the runtime's ProxySelector (SystemProxy.java), as a Go process without a JVM has no way to the network's proxy.
type systemProxyHost struct{}

func init() { driver.SystemProxyHost = systemProxyHost{} }

type systemProxyReply struct {
	err     string
	proxies []string
}

var systemProxies processRequests[systemProxyReply]

// SystemProxies answers with no proxy where the runtime was built before it took the request.
func (systemProxyHost) SystemProxies(ctx context.Context, url string) ([]string, error) {
	r, err := systemProxies.ask(ctx, featSystemProxy, extSystemProxy, func(w *writer) { w.str(url) })
	if errors.Is(err, errRuntimeLacks) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if r.err != "" {
		return nil, errors.New("ProxySelector: " + r.err)
	}
	return r.proxies, nil
}

// deliverSystemProxy hands a msgSystemProxyReply to the request waiting for it.
func deliverSystemProxy(payload []byte) {
	rd := reader{buf: payload}
	id := rd.u32()
	r := systemProxyReply{err: rd.str()}
	for range min(int(rd.u32()), len(rd.buf)/4) {
		r.proxies = append(r.proxies, rd.str())
	}
	systemProxies.deliver(id, r)
}
