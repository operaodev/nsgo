// Package systemproxy sends an app's net/http requests through the proxy of the system's settings, which http.ProxyFromEnvironment does not read:
//
//	transport := http.DefaultTransport.(*http.Transport).Clone()
//	transport.Proxy = systemproxy.ForRequest
//	client := &http.Client{Transport: transport}
//
// It asks CFNetwork on Apple platforms, WinHTTP on Windows, GIO's proxy resolver on Linux and ProxySelector on Android. Only an app that imports it links net/http.
//
// Apple platforms' automatic proxy discovery counts as no proxy, as CFNetwork does not say what it finds.
package systemproxy

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/idna"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/logging"
)

// ForRequest is an http.Transport's Proxy: it answers with the proxy the system's settings give for req, or nil for a direct connection, as for the settings' exceptions, for a host a PAC file sends DIRECT and always for localhost and loopback addresses.
//
// It reads the settings for each request, so a change holds for the next one. A PAC file's answers are kept for half a minute, and one that takes longer than ten seconds or cannot be read is passed over, as browsers do, so a broken one does not keep the app off the network.
//
// Of several proxies it answers with the first that net/http can use: HTTP, HTTPS and SOCKS 5. SOCKS proxies without a version count as SOCKS 5.
//
// On macOS, Windows and Linux the environment comes first: where HTTPS_PROXY or HTTP_PROXY is set, it answers as http.ProxyFromEnvironment does, as it does on platforms without proxy settings to ask, such as the web.
//
// It may be called from any goroutine and waits for the system, so make requests off the engine's goroutine, as always.
func ForRequest(req *http.Request) (*url.URL, error) {
	fake := driver.TestSystemProxies()
	if fake == nil && (!hasSettings || readsEnvironment && environmentHasProxy()) {
		return http.ProxyFromEnvironment(req)
	}
	target, ok := targetURL(req.URL)
	if !ok {
		return nil, nil
	}
	ask := settingsProxies
	if fake != nil {
		ask = fake
	}
	ctx := req.Context()
	proxies, err := ask(ctx, target)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		// The settings name no proxy to report the failure of, so the request goes directly and says itself what does not work.
		report(err)
		return nil, nil
	}
	return first(proxies)
}

// reported is when report last wrote.
var reported struct {
	sync.Mutex
	at time.Time
}

// report logs why the system's proxies are passed over, once in scriptKeep, as every request meets the same failure.
func report(err error) {
	reported.Lock()
	defer reported.Unlock()
	if now := time.Now(); reported.at.IsZero() || now.Sub(reported.at) >= scriptKeep {
		reported.at = now
		logging.Warnf("nsgo: the system's proxy: %v; connecting directly", err)
	}
}

// environmentHasProxy reports whether the environment names a proxy, which http.ProxyFromEnvironment then uses for every request.
func environmentHasProxy() bool {
	for _, name := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy"} {
		if os.Getenv(name) != "" {
			return true
		}
	}
	return false
}

// targetURL is what the system hears of the URL u: without its user and fragment, and for https without its path and query, which a PAC file, often fetched over plain HTTP, has no business reading. It reports false for a URL no proxy serves.
func targetURL(u *url.URL) (string, bool) {
	if u == nil || u.Scheme != "http" && u.Scheme != "https" {
		return "", false
	}
	host := u.Hostname()
	// A name goes to the proxy in Punycode, and exceptions name it so.
	if ascii, err := idna.Lookup.ToASCII(host); err == nil {
		host = ascii
	}
	if host == "" || loopback(host) {
		return "", false
	}
	target := url.URL{Scheme: u.Scheme, Host: host, Path: "/"}
	if port := u.Port(); port != "" {
		target.Host = net.JoinHostPort(host, port)
	} else if strings.Contains(host, ":") {
		target.Host = "[" + host + "]"
	}
	if u.Scheme == "http" {
		target.RawQuery = u.RawQuery
		if u.Path != "" {
			target.Path, target.RawPath = u.Path, u.RawPath
		}
	}
	return target.String(), true
}

func loopback(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// first is the first of proxies, in the form the hosts answer in, that http.Transport can use. Its errors leave the proxies out, as they may hold passwords.
func first(proxies []string) (*url.URL, error) {
	for _, proxy := range proxies {
		scheme, rest, ok := strings.Cut(proxy, "://")
		if !ok {
			continue
		}
		switch scheme = strings.ToLower(scheme); scheme {
		case "direct":
			return nil, nil
		case "http", "https", "socks5", "socks5h":
		case "socks":
			scheme = "socks5"
		default:
			continue
		}
		if u, err := url.Parse(scheme + "://" + rest); err == nil && u.Hostname() != "" {
			return u, nil
		}
	}
	if len(proxies) > 0 {
		return nil, errors.New("systemproxy: net/http can use none of the proxies the system's settings give")
	}
	return nil, nil
}

// proxyURL is the URL of a proxy at host and port, 0 for the scheme's own, with the user's password where the settings hold one.
func proxyURL(scheme, host string, port int, user, password string) string {
	u := url.URL{Scheme: scheme, Host: host}
	if port > 0 {
		u.Host = net.JoinHostPort(host, strconv.Itoa(port))
	} else if strings.Contains(host, ":") {
		u.Host = "[" + host + "]"
	}
	if password != "" {
		u.User = url.UserPassword(user, password)
	}
	return u.String()
}

const direct = "direct://"

// scriptWait bounds how long a request waits for a PAC file, and scriptKeep how long its answer, or its failure, holds.
var (
	scriptWait = 10 * time.Second
	scriptKeep = 30 * time.Second
)
