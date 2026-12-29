package systemproxy

import (
	"context"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

const (
	hasSettings      = true
	readsEnvironment = false
)

var lookups scripts

// settingsProxies asks the runtime's ProxySelector for each request, which hears of every change of the network's proxy and runs its PAC file. Only a runtime that does not answer is remembered, for a while and for every URL.
func settingsProxies(ctx context.Context, target string) ([]string, error) {
	host := driver.SystemProxyHost
	if host == nil {
		return nil, nil
	}
	return lookups.proxies(ctx, "", target, 0, func() ([]string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), scriptWait)
		defer cancel()
		return host.SystemProxies(ctx, target)
	})
}
