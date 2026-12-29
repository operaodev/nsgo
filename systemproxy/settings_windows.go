//go:build windows

package systemproxy

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const (
	hasSettings      = true
	readsEnvironment = true
)

var (
	winhttp                = syscall.NewLazyDLL("winhttp.dll")
	winHTTPGetConfig       = winhttp.NewProc("WinHttpGetIEProxyConfigForCurrentUser")
	winHTTPOpen            = winhttp.NewProc("WinHttpOpen")
	winHTTPSetCallback     = winhttp.NewProc("WinHttpSetStatusCallback")
	winHTTPCreateResolver  = winhttp.NewProc("WinHttpCreateProxyResolver")
	winHTTPGetProxyForURL  = winhttp.NewProc("WinHttpGetProxyForUrlEx")
	winHTTPGetProxyResult  = winhttp.NewProc("WinHttpGetProxyResult")
	winHTTPFreeProxyResult = winhttp.NewProc("WinHttpFreeProxyResult")
	winHTTPCloseHandle     = winhttp.NewProc("WinHttpCloseHandle")
	globalFree             = syscall.NewLazyDLL("kernel32.dll").NewProc("GlobalFree")
)

const (
	winHTTPNoProxy             = 1          // WINHTTP_ACCESS_TYPE_NO_PROXY
	winHTTPAsync               = 0x10000000 // WINHTTP_FLAG_ASYNC
	winHTTPAutoDetect          = 1          // WINHTTP_AUTOPROXY_AUTO_DETECT
	winHTTPConfigURL           = 2          // WINHTTP_AUTOPROXY_CONFIG_URL
	winHTTPDetectDHCP          = 1          // WINHTTP_AUTO_DETECT_TYPE_DHCP
	winHTTPDetectDNS           = 2          // WINHTTP_AUTO_DETECT_TYPE_DNS_A
	winHTTPRequestError        = 0x00200000 // WINHTTP_CALLBACK_STATUS_REQUEST_ERROR and its flag
	winHTTPProxyForURLComplete = 0x01000000 // WINHTTP_CALLBACK_STATUS_GETPROXYFORURL_COMPLETE and its flag
	winHTTPSchemeHTTPS         = 2          // INTERNET_SCHEME_HTTPS
	winHTTPSchemeSOCKS         = 4          // INTERNET_SCHEME_SOCKS

	errorFileNotFound      = syscall.Errno(2)
	errorIOPending         = syscall.Errno(997)
	errorLoginFailure      = syscall.Errno(12015) // ERROR_WINHTTP_LOGIN_FAILURE
	errorScriptUnavailable = syscall.Errno(12167) // ERROR_WINHTTP_UNABLE_TO_DOWNLOAD_SCRIPT
	errorNotDetected       = syscall.Errno(12180) // ERROR_WINHTTP_AUTODETECTION_FAILED
)

// ieProxyConfig is WINHTTP_CURRENT_USER_IE_PROXY_CONFIG, whose strings the caller frees with GlobalFree.
type ieProxyConfig struct {
	autoDetect               int32
	scriptURL, proxy, bypass *uint16
}

// autoProxyOptions is WINHTTP_AUTOPROXY_OPTIONS.
type autoProxyOptions struct {
	flags, detectFlags uint32
	scriptURL          *uint16
	reserved           uintptr
	reservedFlags      uint32
	autoLogon          int32
}

// proxyResult is WINHTTP_PROXY_RESULT.
type proxyResult struct {
	count   uint32
	entries *proxyResultEntry
}

// proxyResultEntry is WINHTTP_PROXY_RESULT_ENTRY.
type proxyResultEntry struct {
	isProxy, bypass, scheme int32
	host                    *uint16
	port                    uint16
}

// asyncResult is WINHTTP_ASYNC_RESULT.
type asyncResult struct {
	result uintptr
	err    uint32
}

var pacFiles scripts

// settingsProxies reads the user's settings for each request and goes by them in Windows' order: a detected PAC file, a set one, then the proxies set by hand.
func settingsProxies(ctx context.Context, target string) ([]string, error) {
	var config ieProxyConfig
	if ok, _, err := winHTTPGetConfig.Call(uintptr(unsafe.Pointer(&config))); ok == 0 {
		if err == errorFileNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("WinHttpGetIEProxyConfigForCurrentUser: %w", err)
	}
	scriptURL, proxy, bypass := takeString(config.scriptURL), takeString(config.proxy), takeString(config.bypass)
	var failure error
	if config.autoDetect != 0 {
		// Detection is on by default and finds nothing on most networks, which is no failure to report.
		proxies, err := pacFiles.proxies(ctx, "", target, scriptKeep, func() ([]string, error) { return runScript("", target) })
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err == nil {
			return proxies, nil
		}
	}
	if scriptURL != "" {
		proxies, err := pacFiles.proxies(ctx, scriptURL, target, scriptKeep, func() ([]string, error) { return runScript(scriptURL, target) })
		if err == nil || ctx.Err() != nil {
			return proxies, err
		}
		failure = err
	}
	scheme, _, _ := strings.Cut(target, ":")
	if found := settingFor(proxy, scheme); found != "" {
		if bypasses(bypass, target) {
			return nil, nil
		}
		return []string{found}, nil
	}
	return nil, failure
}

// takeString copies s and frees it.
func takeString(s *uint16) string {
	if s == nil {
		return ""
	}
	defer globalFree.Call(uintptr(unsafe.Pointer(s)))
	return goString(s)
}

func goString(s *uint16) string {
	if s == nil {
		return ""
	}
	n := 0
	for *(*uint16)(unsafe.Add(unsafe.Pointer(s), 2*n)) != 0 {
		n++
	}
	return syscall.UTF16ToString(unsafe.Slice(s, n))
}

// winSession is the asynchronous WinHTTP session PAC files run in, which goes to them by no proxy.
var winSession struct {
	sync.Once
	handle uintptr
	err    error
}

func session() (uintptr, error) {
	winSession.Do(func() {
		name, _ := syscall.UTF16PtrFromString("NSGo")
		handle, _, err := winHTTPOpen.Call(uintptr(unsafe.Pointer(name)), winHTTPNoProxy, 0, 0, winHTTPAsync)
		if handle == 0 {
			winSession.err = fmt.Errorf("WinHttpOpen: %w", err)
			return
		}
		const invalidCallback = ^uintptr(0) // WINHTTP_INVALID_STATUS_CALLBACK
		if previous, _, err := winHTTPSetCallback.Call(handle, syscall.NewCallback(scriptStatus), winHTTPRequestError|winHTTPProxyForURLComplete, 0); previous == invalidCallback {
			winHTTPCloseHandle.Call(handle)
			winSession.err = fmt.Errorf("WinHttpSetStatusCallback: %w", err)
			return
		}
		winSession.handle = handle
	})
	return winSession.handle, winSession.err
}

// scriptRuns are the channels of the running PAC files, by the context their callback returns, so that no Go pointer crosses.
var scriptRuns struct {
	sync.Map
	last atomic.Uintptr
}

// scriptStatus is the WINHTTP_STATUS_CALLBACK of every run, called on WinHTTP's threads.
func scriptStatus(_, id uintptr, status uint32, info *asyncResult, _ uint32) uintptr {
	done, ok := scriptRuns.LoadAndDelete(id)
	if !ok {
		return 0
	}
	var err syscall.Errno
	if status == winHTTPRequestError {
		err = syscall.Errno(info.err)
	}
	done.(chan syscall.Errno) <- err
	return 0
}

// runScript has WinHTTP fetch and run the PAC file at scriptURL, or the network's own where scriptURL is empty, for target.
func runScript(scriptURL, target string) ([]string, error) {
	proxies, err := runScriptAs(scriptURL, target, false)
	if errors.Is(err, errorLoginFailure) {
		// The user's own login goes only to a server that asks for it, which also leaves WinHTTP's cache out.
		proxies, err = runScriptAs(scriptURL, target, true)
	}
	if errors.Is(err, errorNotDetected) || errors.Is(err, errorScriptUnavailable) || errors.Is(err, errorLoginFailure) {
		err = fmt.Errorf("%w: %w", errNoScript, err)
	}
	return proxies, err
}

func runScriptAs(scriptURL, target string, autoLogon bool) ([]string, error) {
	handle, err := session()
	if err != nil {
		return nil, err
	}
	url, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return nil, err
	}
	options := autoProxyOptions{flags: winHTTPAutoDetect, detectFlags: winHTTPDetectDHCP | winHTTPDetectDNS}
	if scriptURL != "" {
		options = autoProxyOptions{flags: winHTTPConfigURL}
		if options.scriptURL, err = syscall.UTF16PtrFromString(scriptURL); err != nil {
			return nil, err
		}
	}
	if autoLogon {
		options.autoLogon = 1
	}
	var resolver uintptr
	if code, _, _ := winHTTPCreateResolver.Call(handle, uintptr(unsafe.Pointer(&resolver))); code != 0 {
		return nil, fmt.Errorf("WinHttpCreateProxyResolver: %w", syscall.Errno(code))
	}
	defer winHTTPCloseHandle.Call(resolver)
	// The run reads what it was given until it ends.
	defer runtime.KeepAlive(url)
	defer runtime.KeepAlive(&options)
	id, done := scriptRuns.last.Add(1), make(chan syscall.Errno, 1)
	scriptRuns.Store(id, done)
	defer scriptRuns.Delete(id)
	code, _, _ := winHTTPGetProxyForURL.Call(resolver, uintptr(unsafe.Pointer(url)), uintptr(unsafe.Pointer(&options)), id)
	if failure := syscall.Errno(code); failure != errorIOPending && failure != 0 {
		return nil, fmt.Errorf("WinHttpGetProxyForUrlEx: %w", failure)
	}
	slow := time.NewTimer(scriptWait)
	defer slow.Stop()
	select {
	case failure := <-done:
		if failure != 0 {
			return nil, fmt.Errorf("the PAC file failed: %w", failure)
		}
	case <-slow.C:
		return nil, errSlow
	}
	var result proxyResult
	if code, _, _ := winHTTPGetProxyResult.Call(resolver, uintptr(unsafe.Pointer(&result))); code != 0 {
		return nil, fmt.Errorf("WinHttpGetProxyResult: %w", syscall.Errno(code))
	}
	defer winHTTPFreeProxyResult.Call(uintptr(unsafe.Pointer(&result)))
	return resultProxies(unsafe.Slice(result.entries, result.count)), nil
}

func resultProxies(entries []proxyResultEntry) []string {
	var proxies []string
	for _, entry := range entries {
		host := goString(entry.host)
		if entry.isProxy == 0 || host == "" {
			proxies = append(proxies, direct)
			continue
		}
		scheme := "http"
		switch entry.scheme {
		case winHTTPSchemeHTTPS:
			scheme = "https"
		case winHTTPSchemeSOCKS:
			scheme = "socks5"
		}
		proxies = append(proxies, proxyURL(scheme, host, int(entry.port), "", ""))
	}
	return proxies
}
