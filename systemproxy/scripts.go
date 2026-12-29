package systemproxy

import (
	"context"
	"errors"
	"sync"
	"time"
)

var (
	errRecentlyFailed = errors.New("the PAC file failed a moment ago")
	errSlow           = errors.New("the PAC file takes too long")
	// errNoScript is wrapped by the failures that hold for every URL, as the script itself is missing, not only for the one asked about.
	errNoScript = errors.New("the PAC file cannot be read")
)

// maxRuns bounds the kept answers, which are dropped together: a PAC file costs little to run again.
const maxRuns = 512

// scripts runs PAC files: once at a time for each URL, however many requests wait, off their goroutines, so that one that hangs holds none of them longer than scriptWait.
type scripts struct {
	mu sync.Mutex
	// runs are by script and target.
	runs map[[2]string]*run
	// failed holds until when a script counts as failed, so that not every new host waits for one that hangs.
	failed map[string]time.Time
}

type run struct {
	done    chan struct{} // closed once the rest is set
	until   time.Time     // zero while it runs
	proxies []string
	err     error
}

// proxies answers with what ask, which runs script for target, answers or answered within keep. Where the system keeps its scripts to itself, script is any constant and keep 0.
func (s *scripts) proxies(ctx context.Context, script, target string, keep time.Duration, ask func() ([]string, error)) ([]string, error) {
	key := [2]string{script, target}
	s.mu.Lock()
	now := time.Now()
	if now.Before(s.failed[script]) {
		s.mu.Unlock()
		return nil, errRecentlyFailed
	}
	r := s.runs[key]
	if r == nil || !r.until.IsZero() && !now.Before(r.until) {
		if s.runs == nil || len(s.runs) >= maxRuns {
			s.runs = map[[2]string]*run{}
		}
		r = &run{done: make(chan struct{})}
		s.runs[key] = r
		go func() {
			proxies, err := ask()
			s.mu.Lock()
			defer s.mu.Unlock()
			r.proxies, r.err, r.until = proxies, err, time.Now().Add(keep)
			if errors.Is(err, errNoScript) || errors.Is(err, errSlow) {
				s.fail(script)
			} else {
				delete(s.failed, script)
			}
			close(r.done)
		}()
	}
	s.mu.Unlock()
	slow := time.NewTimer(scriptWait)
	defer slow.Stop()
	select {
	case <-r.done:
		return r.proxies, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-slow.C:
		s.mu.Lock()
		defer s.mu.Unlock()
		s.fail(script)
		return nil, errSlow
	}
}

// fail is called with mu held.
func (s *scripts) fail(script string) {
	if s.failed == nil {
		s.failed = map[string]time.Time{}
	}
	s.failed[script] = time.Now().Add(scriptKeep)
}
