//go:build ios && nsgotest

package ios

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"

	"github.com/ebitengine/purego/objc"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/engine"
	"github.com/nsgo-dev/nsgo/internal/platform/apple"
	"github.com/nsgo-dev/nsgo/internal/platform/objcblock"
)

var embedClasses = sync.OnceFunc(registerEmbedClasses)

// blockRefs is how many references a heap block has, from its header's flags: retainCount is always 1 for a block.
func blockRefs(block objc.Block) int {
	header := *(**struct {
		isa   uintptr
		flags uint32
	})(unsafe.Pointer(&block))
	return int(header.flags & 0xfffe >> 1)
}

// NSGoView's onStopped runs once when the app could not start, and neither for a failure the app outlives nor for a view the host stops or releases. The host may release the view in either block, which stays alive while it runs (https://github.com/nsgo-dev/nsgo/issues/6657).
func TestEmbeddedViewHearsTheAppStop(t *testing.T) {
	shown := func(cx *core.Scope) core.Node {
		cx.OnHostEvent("break", func(any) { panic("broken handler") })
		return core.Text{Content: "shown"}
	}
	breakHandler := func(view objc.ID) {
		view.Send(sel("send:data:"), apple.NSString("break"), objc.ID(0))
	}
	for _, c := range []struct {
		name string
		app  engine.App
		// releaseIn is the block the host releases the view in.
		releaseIn string
		// then is what the host does once the app has started, on the main thread.
		then func(view objc.ID)
		want []string
	}{
		{"the app cannot start", func(*core.Scope) core.Node { panic("broken start") }, "stopped", nil, []string{"error broken start", "stopped broken start"}},
		{"the app cannot start and the host releases the view in onError", func(*core.Scope) core.Node { panic("broken start") }, "error", nil, []string{"error broken start"}},
		{"a handler panics", shown, "", breakHandler, []string{"error broken handler"}},
		{"a handler panics and the host releases the view in onError", shown, "error", breakHandler, []string{"error broken handler"}},
		{"a handler panics as the host stops the view", shown, "", func(view objc.ID) {
			breakHandler(view)
			view.Send(sel("stop"))
		}, nil},
		{"the host stops the view", shown, "", func(view objc.ID) { view.Send(sel("stop")) }, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			var heard []string // the main thread's
			var view, window objc.ID
			released := false
			release := func() {
				if !released {
					released = true
					pool := objc.ID(apple.Class("NSAutoreleasePool")).Send(selNew)
					view.Send(sel("removeFromSuperview"))
					view.Send(selRelease)
					pool.Send(sel("drain"))
				}
			}
			hear := func(kind string) objc.ID {
				block := objcblock.New(func(block objc.Block, message objc.ID) {
					line, _, _ := strings.Cut(strings.TrimPrefix(apple.GoString(message), "panic: "), "\n")
					heard = append(heard, kind+" "+line)
					if kind != c.releaseIn {
						return
					}
					release()
					if embedded(view) != nil {
						t.Error("the view outlived its release")
					}
					// The test's own reference, and the call's.
					if n := blockRefs(block); n != 2 {
						t.Errorf("on%s has %d references as it runs after the view is gone, want 2", kind, n)
					}
				})
				t.Cleanup(func() { onMainSync(block.Release) })
				return objc.ID(block)
			}
			app, opts := embedApp, embedOpts
			t.Cleanup(func() {
				onMainSync(func() {
					release()
					window.Send(selRelease)
					embedApp, embedOpts = app, opts
				})
			})
			onMainSync(func() {
				if classView == 0 {
					loadUIKit()
				}
				embedClasses()
				embedApp, embedOpts = c.app, Options{ID: "dev.nsgo.embedtest"}
				window = objc.ID(apple.Class("UIWindow")).Send(selAlloc).Send(selInitWithFrame, apple.Rect(0, 0, 390, 844))
				view = objc.ID(apple.Class("NSGoView")).Send(selAlloc).Send(selInitWithFrame, apple.Rect(0, 0, 390, 844))
				view.Send(sel("setOnError:"), hear("error"))
				view.Send(sel("setOnStopped:"), hear("stopped"))
				window.Send(selAddSubview, view)
			})
			settle := func() {
				// The engine's reports reach the main thread after it.
				for range 20 {
					time.Sleep(20 * time.Millisecond)
					onMainSync(func() {})
				}
			}
			settle()
			if c.then != nil {
				onMainSync(func() { c.then(view) })
				settle()
			}
			onMainSync(release)
			settle()
			var got []string
			onMainSync(func() { got = slices.Clone(heard) })
			if !slices.Equal(got, c.want) {
				t.Errorf("the host heard %q, want %q", got, c.want)
			}
		})
	}
}
