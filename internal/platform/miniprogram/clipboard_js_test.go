//go:build js && wasm

package miniprogram

import (
	"strings"
	"syscall/js"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func TestMiniProgramSetClipboardWasmBridge(t *testing.T) {
	await := func(t *testing.T, ch <-chan driver.Event) driver.Event {
		t.Helper()
		select {
		case ev := <-ch:
			return ev
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for EventClipboard")
			return driver.Event{}
		}
	}

	t.Run("success-and-duplicate-callback", func(t *testing.T) {
		api := js.Global().Get("Object").New()
		var gotData string
		fn := js.FuncOf(func(_ js.Value, args []js.Value) any {
			opts := args[0]
			gotData = opts.Get("data").String()
			opts.Get("success").Invoke(map[string]any{})
			// Duplicate fail or success must be ignored once settled.
			opts.Get("fail").Invoke(map[string]any{"errMsg": "late fail"})
			return nil
		})
		defer fn.Release()
		api.Set("setClipboardData", fn)

		events := make(chan driver.Event, 4)
		s := &surface{api: api}
		s.writeClipboard(&driver.MountItem{Kind: driver.ItemSetClipboard, Count: 21, Value: "copied"}, func(ev driver.Event) { events <- ev })

		ev := await(t, events)
		res, ok := ev.Data.(driver.ClipboardResult)
		if !ok || ev.Kind != driver.EventClipboard || ev.Count != 21 || res.Err != nil || gotData != "copied" {
			t.Fatalf("event=%+v res=%+v data=%q", ev, res, gotData)
		}
		if len(events) != 0 {
			t.Fatalf("unexpected duplicate events: %d", len(events))
		}
	})

	t.Run("fail-errMsg-and-alipay-errorMessage", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			key  string
			msg  string
		}{
			{"wechat-errMsg", "errMsg", "setClipboardData:fail privacy denied"},
			{"alipay-errorMessage", "errorMessage", "clipboard forbidden"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				api := js.Global().Get("Object").New()
				fn := js.FuncOf(func(_ js.Value, args []js.Value) any {
					args[0].Get("fail").Invoke(map[string]any{tc.key: tc.msg})
					return nil
				})
				defer fn.Release()
				api.Set("setClipboardData", fn)

				events := make(chan driver.Event, 2)
				s := &surface{api: api}
				s.writeClipboard(&driver.MountItem{Kind: driver.ItemSetClipboard, Count: 22, Value: "secret"}, func(ev driver.Event) { events <- ev })

				ev := await(t, events)
				res, ok := ev.Data.(driver.ClipboardResult)
				if !ok || ev.Count != 22 || res.Err == nil || res.Err.Error() != tc.msg {
					t.Fatalf("event=%+v res=%+v, want %q", ev, res, tc.msg)
				}
			})
		}
	})

	t.Run("missing-api-and-sync-throw", func(t *testing.T) {
		events := make(chan driver.Event, 2)
		send := func(ev driver.Event) { events <- ev }
		s := &surface{api: js.Global().Get("Object").New()}
		s.writeClipboard(&driver.MountItem{Kind: driver.ItemSetClipboard, Count: 23, Value: "missing"}, send)
		ev := await(t, events)
		if res, ok := ev.Data.(driver.ClipboardResult); !ok || ev.Count != 23 || res.Err == nil {
			t.Fatalf("missing setClipboardData event=%+v", ev)
		}

		throwAPI := js.Global().Get("Function").New(`return { setClipboardData() { throw new Error("quota exceeded") } }`).Invoke()
		s = &surface{api: throwAPI}
		s.writeClipboard(&driver.MountItem{Kind: driver.ItemSetClipboard, Count: 24, Value: "huge"}, send)
		ev = await(t, events)
		res, ok := ev.Data.(driver.ClipboardResult)
		if !ok || ev.Count != 24 || res.Err == nil || !strings.Contains(res.Err.Error(), "quota exceeded") {
			t.Fatalf("sync throw event=%+v res=%+v", ev, res)
		}
	})

	t.Run("fire-and-forget-count-zero", func(t *testing.T) {
		api := js.Global().Get("Object").New()
		called := false
		fn := js.FuncOf(func(_ js.Value, args []js.Value) any {
			called = true
			args[0].Get("success").Invoke(map[string]any{})
			return nil
		})
		defer fn.Release()
		api.Set("setClipboardData", fn)

		events := make(chan driver.Event, 2)
		s := &surface{api: api}
		s.writeClipboard(&driver.MountItem{Kind: driver.ItemSetClipboard, Count: 0, Value: "quiet"}, func(ev driver.Event) { events <- ev })
		if !called || len(events) != 0 {
			t.Fatalf("called=%v events=%d", called, len(events))
		}
	})
}
