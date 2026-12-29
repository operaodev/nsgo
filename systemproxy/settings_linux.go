//go:build linux && !android

package systemproxy

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	hasSettings      = true
	readsEnvironment = true
)

// gio is GIO's proxy resolver, which reads GNOME's settings, those of KDE and others through libproxy, or the desktop portal inside a sandbox, by the modules the system has. It may be called on any thread.
var gio struct {
	once     sync.Once
	resolver uintptr
	err      error

	lookup            func(resolver uintptr, uri string, cancellable uintptr, err **gError) **byte
	cancellableNew    func() uintptr
	cancellableCancel func(cancellable uintptr)
	unref             func(object uintptr)
	freeError         func(err *gError)
	domainName        func(domain uint32) string
	freeStrings       func(strings **byte)
}

// gError is a GError, whose message is left alone, as it can name the URL asked for or a proxy with its password.
type gError struct {
	domain  uint32
	code    int32
	message *byte
}

func loadGIO() error {
	gio.once.Do(func() {
		open := func(names ...string) uintptr {
			for _, name := range names {
				if lib, err := purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_GLOBAL); err == nil {
					return lib
				}
			}
			if gio.err == nil {
				gio.err = fmt.Errorf("%s not found", names[0])
			}
			return 0
		}
		lib, gobject, glib := open("libgio-2.0.so.0", "libgio-2.0.so"), open("libgobject-2.0.so.0", "libgobject-2.0.so"), open("libglib-2.0.so.0", "libglib-2.0.so")
		if gio.err != nil {
			return
		}
		purego.RegisterLibFunc(&gio.lookup, lib, "g_proxy_resolver_lookup")
		purego.RegisterLibFunc(&gio.cancellableNew, lib, "g_cancellable_new")
		purego.RegisterLibFunc(&gio.cancellableCancel, lib, "g_cancellable_cancel")
		purego.RegisterLibFunc(&gio.unref, gobject, "g_object_unref")
		purego.RegisterLibFunc(&gio.freeError, glib, "g_error_free")
		purego.RegisterLibFunc(&gio.domainName, glib, "g_quark_to_string")
		purego.RegisterLibFunc(&gio.freeStrings, glib, "g_strfreev")
		var defaultResolver func() uintptr
		purego.RegisterLibFunc(&defaultResolver, lib, "g_proxy_resolver_get_default")
		if gio.resolver = defaultResolver(); gio.resolver == 0 {
			gio.err = errors.New("GIO has no proxy resolver")
		}
	})
	return gio.err
}

var lookups scripts

// settingsProxies asks the resolver for each request: it keeps the settings and their PAC file itself, and hears their changes in the main context, which GTK runs. Only a lookup that hangs is remembered, for a while and for every URL.
func settingsProxies(ctx context.Context, target string) ([]string, error) {
	return lookups.proxies(ctx, "", target, 0, func() ([]string, error) { return lookUp(target) })
}

func lookUp(target string) ([]string, error) {
	if err := loadGIO(); err != nil {
		return nil, err
	}
	cancellable := gio.cancellableNew()
	defer gio.unref(cancellable)
	cancelled := make(chan struct{})
	slow := time.AfterFunc(scriptWait, func() {
		defer close(cancelled)
		gio.cancellableCancel(cancellable)
	})
	var failure *gError
	list := gio.lookup(gio.resolver, target, cancellable, &failure)
	if !slow.Stop() {
		// The cancellable must outlive its cancel.
		<-cancelled
		if list == nil {
			if failure != nil {
				gio.freeError(failure)
			}
			return nil, errSlow
		}
	}
	if list == nil {
		if failure == nil {
			return nil, nil
		}
		defer gio.freeError(failure)
		return nil, fmt.Errorf("GIO's proxy resolver: %s %d", gio.domainName(failure.domain), failure.code)
	}
	defer gio.freeStrings(list)
	var proxies []string
	for p := list; *p != nil; p = (**byte)(unsafe.Add(unsafe.Pointer(p), unsafe.Sizeof(*p))) {
		n := 0
		for *(*byte)(unsafe.Add(unsafe.Pointer(*p), n)) != 0 {
			n++
		}
		proxies = append(proxies, string(unsafe.Slice(*p, n)))
	}
	return proxies, nil
}
