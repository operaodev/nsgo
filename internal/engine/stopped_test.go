package engine

import (
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

// brokenComponent panics as it renders.
type brokenComponent struct{}

func (brokenComponent) Render(*core.Scope) core.Node { panic("broken component") }

// A host tells an app that is gone from one that goes on by OnStopped: it runs once when starting the app left nothing to show, and never for a failure the app outlives or for the host's own Close.
func TestHostHearsTheAppStop(t *testing.T) {
	text := func(s string) core.Node { return core.Text{Content: s} }
	for _, c := range []struct {
		name string
		app  App
		want []string
	}{
		{"the root panics", func(*core.Scope) core.Node { panic("broken root") }, []string{"error broken root", "stopped broken root"}},
		{"the only component panics", func(*core.Scope) core.Node { return brokenComponent{} }, []string{"error broken component", "stopped broken component"}},
		{"one of two components panics", func(*core.Scope) core.Node { return core.Group{brokenComponent{}, text("shown")} }, []string{"error broken component"}},
		{"a boundary shows the failure", func(*core.Scope) core.Node {
			return core.Catch{Try: func(*core.Scope) core.Node { return brokenComponent{} },
				Fallback: func(*core.Scope, error, func()) core.Node { return text("failed") }}
		}, nil},
		{"the app shows nothing yet", func(*core.Scope) core.Node { return nil }, nil},
		{"a handler panics", func(cx *core.Scope) core.Node {
			cx.OnHostEvent("press", func(any) { panic("broken handler") })
			return text("shown")
		}, []string{"error broken handler"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var got []string
			hear := func(kind string) func(error) {
				return func(err error) {
					line, _, _ := strings.Cut(strings.TrimPrefix(err.Error(), "panic: "), "\n")
					got = append(got, kind+" "+line)
				}
			}
			host := NewHost()
			e := Start(&recorder{}, c.app, Options{Size: driver.Size{Width: 200, Height: 100},
				Host: HostOptions{Channel: host, OnError: hear("error"), OnStopped: hear("stopped")}})
			e.Sync()
			if err := host.Send("press", nil); err != nil {
				t.Fatal(err)
			}
			e.Sync()
			e.Close()
			<-e.exited
			if !slices.Equal(got, c.want) {
				t.Errorf("the host heard %q, want %q", got, c.want)
			}
		})
	}
}

// A fault while the app ends for its host is an error, not an end the host did not ask for.
func TestHostClosingAFaultyAppHearsNoStop(t *testing.T) {
	var failures, stops int
	e := Start(&recorder{}, func(*core.Scope) core.Node { return core.Text{Content: "shown"} }, Options{
		BeforeDispose: func() { panic("broken disposal") },
		Host:          HostOptions{Channel: NewHost(), OnError: func(error) { failures++ }, OnStopped: func(error) { stops++ }}})
	e.Sync()
	e.Close()
	<-e.exited
	if failures != 1 || stops != 0 {
		t.Errorf("closing reported %d failures and %d stops, want 1 and 0", failures, stops)
	}
}
