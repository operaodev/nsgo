//go:build darwin

package systemproxy

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"structs"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	hasSettings = true
	// readsEnvironment is off on iOS, tvOS and watchOS, whose apps get no environment from the user.
	readsEnvironment = runtime.GOOS == "darwin"
)

// cf holds CoreFoundation and CFNetwork, whose functions here take and return CFTypeRefs as uintptrs and may be called on any thread (CFProxySupport.h).
var cf struct {
	once sync.Once
	err  error

	release           func(uintptr)
	equal             func(a, b uintptr) bool
	arrayCount        func(array uintptr) int
	arrayValue        func(array uintptr, i int) uintptr
	dictionaryValue   func(dictionary, key uintptr) uintptr
	numberValue       func(number uintptr, kind int, value *int64) bool
	stringCreate      func(allocator uintptr, bytes *byte, length int, encoding uint32, external bool) uintptr
	stringLength      func(s uintptr) int
	stringMaxSize     func(length int, encoding uint32) int
	stringGet         func(s uintptr, buffer *byte, size int, encoding uint32) bool
	urlCreate         func(allocator uintptr, bytes *byte, length int, encoding uint32, base uintptr) uintptr
	urlString         func(url uintptr) uintptr
	errorCode         func(err uintptr) int
	errorDomain       func(err uintptr) uintptr
	runLoopCurrent    func() uintptr
	runLoopAddSource  func(loop, source, mode uintptr)
	runLoopRun        func(mode uintptr, seconds float64, returnAfterSource bool) int32
	runLoopStop       func(loop uintptr)
	sourceInvalidate  func(source uintptr)
	copySettings      func() uintptr
	copyProxies       func(url, settings uintptr) uintptr
	copyScriptProxies func(script, url uintptr, err *uintptr) uintptr
	executeScriptURL  func(scriptURL, url, callback uintptr, client *cfStreamClientContext) uintptr

	// scriptDone is the C function of the package's scriptDone, and mode the run loop mode PAC files run in.
	scriptDone, mode uintptr

	typeKey, hostKey, portKey, userKey, passwordKey, scriptURLKey, scriptKey uintptr
	typeNone, typeHTTP, typeHTTPS, typeSOCKS, typeScriptURL, typeScript      uintptr
}

const (
	cfStringEncodingUTF8 = 0x08000100 // kCFStringEncodingUTF8
	cfNumberSInt64Type   = 4          // kCFNumberSInt64Type
)

// cfStreamClientContext is CFStreamClientContext, which CFNetwork copies.
type cfStreamClientContext struct {
	_                                structs.HostLayout
	version                          int
	info                             uintptr
	retain, release, copyDescription uintptr
}

func loadCF() error {
	cf.once.Do(func() {
		foundation, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			cf.err = err
			return
		}
		network, err := purego.Dlopen("/System/Library/Frameworks/CFNetwork.framework/CFNetwork", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			cf.err = err
			return
		}
		purego.RegisterLibFunc(&cf.release, foundation, "CFRelease")
		purego.RegisterLibFunc(&cf.equal, foundation, "CFEqual")
		purego.RegisterLibFunc(&cf.arrayCount, foundation, "CFArrayGetCount")
		purego.RegisterLibFunc(&cf.arrayValue, foundation, "CFArrayGetValueAtIndex")
		purego.RegisterLibFunc(&cf.dictionaryValue, foundation, "CFDictionaryGetValue")
		purego.RegisterLibFunc(&cf.numberValue, foundation, "CFNumberGetValue")
		purego.RegisterLibFunc(&cf.stringCreate, foundation, "CFStringCreateWithBytes")
		purego.RegisterLibFunc(&cf.stringLength, foundation, "CFStringGetLength")
		purego.RegisterLibFunc(&cf.stringMaxSize, foundation, "CFStringGetMaximumSizeForEncoding")
		purego.RegisterLibFunc(&cf.stringGet, foundation, "CFStringGetCString")
		purego.RegisterLibFunc(&cf.urlCreate, foundation, "CFURLCreateWithBytes")
		purego.RegisterLibFunc(&cf.urlString, foundation, "CFURLGetString")
		purego.RegisterLibFunc(&cf.errorCode, foundation, "CFErrorGetCode")
		purego.RegisterLibFunc(&cf.errorDomain, foundation, "CFErrorGetDomain")
		purego.RegisterLibFunc(&cf.runLoopCurrent, foundation, "CFRunLoopGetCurrent")
		purego.RegisterLibFunc(&cf.runLoopAddSource, foundation, "CFRunLoopAddSource")
		purego.RegisterLibFunc(&cf.runLoopRun, foundation, "CFRunLoopRunInMode")
		purego.RegisterLibFunc(&cf.runLoopStop, foundation, "CFRunLoopStop")
		purego.RegisterLibFunc(&cf.sourceInvalidate, foundation, "CFRunLoopSourceInvalidate")
		purego.RegisterLibFunc(&cf.copySettings, network, "CFNetworkCopySystemProxySettings")
		purego.RegisterLibFunc(&cf.copyProxies, network, "CFNetworkCopyProxiesForURL")
		purego.RegisterLibFunc(&cf.copyScriptProxies, network, "CFNetworkCopyProxiesForAutoConfigurationScript")
		purego.RegisterLibFunc(&cf.executeScriptURL, network, "CFNetworkExecuteProxyAutoConfigurationURL")
		for name, constant := range map[string]*uintptr{
			"kCFProxyTypeKey":                         &cf.typeKey,
			"kCFProxyHostNameKey":                     &cf.hostKey,
			"kCFProxyPortNumberKey":                   &cf.portKey,
			"kCFProxyUsernameKey":                     &cf.userKey,
			"kCFProxyPasswordKey":                     &cf.passwordKey,
			"kCFProxyAutoConfigurationURLKey":         &cf.scriptURLKey,
			"kCFProxyAutoConfigurationJavaScriptKey":  &cf.scriptKey,
			"kCFProxyTypeNone":                        &cf.typeNone,
			"kCFProxyTypeHTTP":                        &cf.typeHTTP,
			"kCFProxyTypeHTTPS":                       &cf.typeHTTPS,
			"kCFProxyTypeSOCKS":                       &cf.typeSOCKS,
			"kCFProxyTypeAutoConfigurationURL":        &cf.typeScriptURL,
			"kCFProxyTypeAutoConfigurationJavaScript": &cf.typeScript,
		} {
			symbol, err := purego.Dlsym(network, name)
			if err != nil {
				cf.err = err
				return
			}
			*constant = **(**uintptr)(unsafe.Pointer(&symbol))
		}
		// A mode of its own, so that a script's thread runs nothing but its source.
		cf.mode = cfString("dev.oneo.nsgo.systemproxy")
		cf.scriptDone = purego.NewCallback(scriptDone)
	})
	return cf.err
}

// cfString makes a CFString the caller releases.
func cfString(s string) uintptr {
	b := append([]byte(s), 0)
	return cf.stringCreate(0, &b[0], len(s), cfStringEncodingUTF8, false)
}

// cfURL makes a CFURL the caller releases, or 0 for what is none.
func cfURL(s string) uintptr {
	b := append([]byte(s), 0)
	return cf.urlCreate(0, &b[0], len(s), cfStringEncodingUTF8, 0)
}

func goString(s uintptr) string {
	if s == 0 {
		return ""
	}
	buffer := make([]byte, cf.stringMaxSize(cf.stringLength(s), cfStringEncodingUTF8)+1)
	if !cf.stringGet(s, &buffer[0], len(buffer), cfStringEncodingUTF8) {
		return ""
	}
	text, _, _ := strings.Cut(string(buffer), "\x00")
	return text
}

// settingsProxies reads the system's settings for each request, as CFNetwork keeps them current.
func settingsProxies(ctx context.Context, target string) ([]string, error) {
	if err := loadCF(); err != nil {
		return nil, err
	}
	settings := cf.copySettings()
	if settings == 0 {
		return nil, nil
	}
	defer cf.release(settings)
	return proxiesIn(ctx, settings, target)
}

// appleProxy is an entry of CFNetwork's lists: a proxy, or a PAC file, by its URL or its text, that names some.
type appleProxy struct{ proxy, scriptURL, script string }

var pacFiles scripts

// proxiesIn answers for target with the proxies of settings, a CFDictionary such as CFNetworkCopySystemProxySettings returns, running its PAC file. CFNetwork lists what to use when that fails after it, at least a direct connection.
func proxiesIn(ctx context.Context, settings uintptr, target string) ([]string, error) {
	url := cfURL(target)
	if url == 0 {
		return nil, nil
	}
	list := cf.copyProxies(url, settings)
	entries := entriesOf(list)
	if list != 0 {
		cf.release(list)
	}
	cf.release(url)
	var proxies []string
	var failure error
	for _, entry := range entries {
		var found []string
		var err error
		switch {
		case entry.scriptURL != "":
			found, err = pacFiles.proxies(ctx, entry.scriptURL, target, scriptKeep, func() ([]string, error) { return runScriptURL(entry.scriptURL, target) })
		case entry.script != "":
			found, err = pacFiles.proxies(ctx, entry.script, target, scriptKeep, func() ([]string, error) { return runScript(entry.script, target) })
		default:
			found = []string{entry.proxy}
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			failure = err
			continue
		}
		if entry.proxy == "" {
			return found, nil
		}
		proxies = append(proxies, found...)
	}
	if failure != nil && (len(proxies) == 0 || proxies[0] == direct) {
		return nil, failure
	}
	return proxies, nil
}

// entriesOf reads a CFArray of proxies, leaving out the kinds a request over HTTP has no use for.
func entriesOf(list uintptr) []appleProxy {
	if list == 0 {
		return nil
	}
	var entries []appleProxy
	for i := range cf.arrayCount(list) {
		d := cf.arrayValue(list, i)
		text := func(key uintptr) string { return goString(cf.dictionaryValue(d, key)) }
		scheme := ""
		switch kind := cf.dictionaryValue(d, cf.typeKey); {
		case kind == 0:
			continue
		case cf.equal(kind, cf.typeNone):
			entries = append(entries, appleProxy{proxy: direct})
			continue
		case cf.equal(kind, cf.typeScriptURL):
			if url := cf.dictionaryValue(d, cf.scriptURLKey); url != 0 {
				entries = append(entries, appleProxy{scriptURL: goString(cf.urlString(url))})
			}
			continue
		case cf.equal(kind, cf.typeScript):
			if script := text(cf.scriptKey); script != "" {
				entries = append(entries, appleProxy{script: script})
			}
			continue
		case cf.equal(kind, cf.typeHTTP), cf.equal(kind, cf.typeHTTPS):
			// Both speak HTTP to the proxy: the HTTPS kind is the one that tunnels https URLs.
			scheme = "http"
		case cf.equal(kind, cf.typeSOCKS):
			scheme = "socks5"
		default:
			continue
		}
		var port int64
		if number := cf.dictionaryValue(d, cf.portKey); number != 0 {
			cf.numberValue(number, cfNumberSInt64Type, &port)
		}
		if host := text(cf.hostKey); host != "" {
			entries = append(entries, appleProxy{proxy: proxyURL(scheme, host, int(port), text(cf.userKey), text(cf.passwordKey))})
		}
	}
	return entries
}

// proxyList is the proxies of a CFArray a PAC file gave, which holds no further PAC file.
func proxyList(list uintptr) []string {
	var proxies []string
	for _, entry := range entriesOf(list) {
		if entry.proxy != "" {
			proxies = append(proxies, entry.proxy)
		}
	}
	return proxies
}

// scriptError is a CFError without its description, which can name the URL asked for.
func scriptError(err uintptr) error {
	if err == 0 {
		return errors.New("the PAC file gave no answer")
	}
	return fmt.Errorf("the PAC file failed: %s %d", goString(cf.errorDomain(err)), cf.errorCode(err))
}

func runScript(script, target string) ([]string, error) {
	url, text := cfURL(target), cfString(script)
	defer cf.release(url)
	defer cf.release(text)
	var failure uintptr
	list := cf.copyScriptProxies(text, url, &failure)
	if list == 0 {
		err := scriptError(failure)
		if failure != 0 {
			cf.release(failure)
		}
		return nil, err
	}
	defer cf.release(list)
	return proxyList(list), nil
}

// scriptRuns are the PAC files CFNetwork is running, by the ID its callback returns, so that no Go pointer crosses.
var scriptRuns struct {
	sync.Map
	last atomic.Uintptr
}

type scriptResult struct {
	done    bool
	proxies []string
	err     error
}

// scriptDone is the CFProxyAutoConfigurationResultCallback of every run, called on the thread that runs its loop.
func scriptDone(id, list, failure uintptr) {
	if r, ok := scriptRuns.Load(id); ok {
		r := r.(*scriptResult)
		r.done = true
		if list == 0 {
			r.err = scriptError(failure)
		} else {
			r.proxies = proxyList(list)
		}
	}
	cf.runLoopStop(cf.runLoopCurrent())
}

// runScriptURL has CFNetwork fetch and run the PAC file at scriptURL for target, in the run loop of a thread it holds meanwhile.
func runScriptURL(scriptURL, target string) ([]string, error) {
	script := cfURL(scriptURL)
	if script == 0 {
		return nil, fmt.Errorf("%w: its URL is invalid", errNoScript)
	}
	defer cf.release(script)
	url := cfURL(target)
	defer cf.release(url)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	id, r := scriptRuns.last.Add(1), &scriptResult{}
	scriptRuns.Store(id, r)
	defer scriptRuns.Delete(id)
	source := cf.executeScriptURL(script, url, cf.scriptDone, &cfStreamClientContext{info: id})
	if source == 0 {
		return nil, errNoScript
	}
	defer cf.release(source)
	defer cf.sourceInvalidate(source)
	cf.runLoopAddSource(cf.runLoopCurrent(), source, cf.mode)
	cf.runLoopRun(cf.mode, scriptWait.Seconds(), false)
	if !r.done {
		return nil, errSlow
	}
	return r.proxies, r.err
}
