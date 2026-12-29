package systemproxy

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func waitAtMost(t *testing.T, wait time.Duration) {
	old := scriptWait
	scriptWait = wait
	t.Cleanup(func() { scriptWait = old })
}

func TestScriptsKeepAnswers(t *testing.T) {
	var s scripts
	var asks atomic.Int32
	ask := func(answer string) func() ([]string, error) {
		return func() ([]string, error) { asks.Add(1); return []string{answer}, nil }
	}
	get := func(script, target string, keep time.Duration, answer string) string {
		got, err := s.proxies(t.Context(), script, target, keep, ask(answer))
		if err != nil || len(got) != 1 {
			t.Fatalf("%v, %v", got, err)
		}
		return got[0]
	}
	get("pac", "a", time.Hour, "1")
	if got := get("pac", "a", time.Hour, "2"); got != "1" || asks.Load() != 1 {
		t.Errorf("a kept answer: %s after %d runs", got, asks.Load())
	}
	if got := get("pac", "b", time.Hour, "2"); got != "2" {
		t.Errorf("another target: %s", got)
	}
	if got := get("other", "a", time.Hour, "3"); got != "3" {
		t.Errorf("another script, as after the settings change: %s", got)
	}
	get("pac", "c", 0, "1")
	if got := get("pac", "c", 0, "2"); got != "2" {
		t.Errorf("an answer not to keep: %s", got)
	}
	for i := range 2 * maxRuns {
		get("pac", fmt.Sprint(i), time.Hour, "1")
	}
	if len(s.runs) > maxRuns {
		t.Errorf("%d answers kept", len(s.runs))
	}
}

// TestSlowScript has many requests share the one run of a script that hangs, none waiting longer than scriptWait, nor a request to another host at all, until the script ends well.
func TestSlowScript(t *testing.T) {
	waitAtMost(t, 50*time.Millisecond)
	var s scripts
	release, asks := make(chan struct{}), atomic.Int32{}
	hang := func() ([]string, error) {
		asks.Add(1)
		<-release
		return []string{direct}, nil
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := s.proxies(t.Context(), "pac", "a", time.Hour, hang); !errors.Is(err, errSlow) && !errors.Is(err, errRecentlyFailed) {
				t.Errorf("a script that hangs: %v", err)
			}
		})
	}
	wg.Wait()
	if asks.Load() != 1 {
		t.Errorf("%d runs for one target", asks.Load())
	}
	if _, err := s.proxies(t.Context(), "pac", "b", time.Hour, hang); !errors.Is(err, errRecentlyFailed) || asks.Load() != 1 {
		t.Errorf("another host after it hung: %v, %d runs", err, asks.Load())
	}
	run := s.runs[[2]string{"pac", "a"}]
	close(release)
	<-run.done
	if got, err := s.proxies(t.Context(), "pac", "a", time.Hour, hang); err != nil || !slices.Equal(got, []string{direct}) || asks.Load() != 1 {
		t.Errorf("after it ended: %v, %v, %d runs", got, err, asks.Load())
	}
}

func TestScriptFailures(t *testing.T) {
	var s scripts
	broken := errors.New("a throw for this URL")
	if _, err := s.proxies(t.Context(), "pac", "a", time.Hour, func() ([]string, error) { return nil, broken }); !errors.Is(err, broken) {
		t.Errorf("a script that fails: %v", err)
	}
	fine := func() ([]string, error) { return []string{direct}, nil }
	if _, err := s.proxies(t.Context(), "pac", "b", time.Hour, fine); err != nil {
		t.Errorf("another host after a failure for one: %v", err)
	}
	if _, err := s.proxies(t.Context(), "missing", "a", time.Hour, func() ([]string, error) { return nil, errNoScript }); !errors.Is(err, errNoScript) {
		t.Errorf("a missing script: %v", err)
	}
	if _, err := s.proxies(t.Context(), "missing", "b", time.Hour, fine); !errors.Is(err, errRecentlyFailed) {
		t.Errorf("another host after the script was missing: %v", err)
	}
	release := make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.proxies(ctx, "pac", "c", time.Hour, func() ([]string, error) { <-release; return nil, nil }); !errors.Is(err, context.Canceled) {
		t.Errorf("a request that ended: %v", err)
	}
	close(release)
}
