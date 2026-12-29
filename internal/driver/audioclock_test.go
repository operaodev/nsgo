package driver

import (
	"math"
	"testing"
	"time"
)

// TestAudioClockSchedulesOnTheRunningClock schedules two starts 500 ms apart, the second 70 ms later, on contexts whose clock runs, starts late or stands still across a suspension, and checks that each lands where the context's clock reaches its time, so they stay 500 ms apart.
func TestAudioClockSchedulesOnTheRunningClock(t *testing.T) {
	const quantum = 128.0 / 48000
	t0 := time.Unix(1000, 0)
	since := func(w time.Time, d time.Duration) float64 { return w.Sub(t0.Add(d)).Seconds() }
	for _, tc := range []struct {
		name string
		// clock is the context's time at w on the Go clock, before render callbacks step it, and whether the context reports running.
		clock func(w time.Time) (float64, bool)
	}{
		{"a running clock", func(w time.Time) (float64, bool) { return 3 + since(w, 0), true }},
		// A context reports running before its first render, which Chrome holds back until a source plays.
		{"a clock that starts late", func(w time.Time) (float64, bool) { return max(since(w, 100*time.Millisecond), 0), true }},
		// The clock stops at 5 s when the context is suspended, before the first start; the context reports running again at 120 ms and renders from 150 ms.
		{"a clock resumed after a suspension", func(w time.Time) (float64, bool) {
			if w.Before(t0.Add(-10 * time.Millisecond)) {
				return 5 + since(w, -10*time.Millisecond), true
			}
			return 5 + max(since(w, 150*time.Millisecond), 0), !w.Before(t0.Add(120 * time.Millisecond))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var c AudioClock
			update := func(w time.Time) bool {
				exact, running := tc.clock(w)
				return c.Update(w, math.Floor(exact/quantum)*quantum, running)
			}
			// A start keeps its context time unless it was scheduled on a pending anchor, which moves it once the clock runs, as the backends move their sources.
			type start struct {
				at      time.Time
				when    float64
				pending bool
			}
			var starts []*start
			step := func(w time.Time) {
				if update(w) {
					for _, s := range starts {
						if s.pending {
							s.when, s.pending = c.Time(s.at), false
						}
					}
				}
			}
			schedule := func(w, at time.Time) {
				step(w)
				starts = append(starts, &start{at: at, when: c.Time(at), pending: c.Pending()})
			}
			// The context ran before, so the clock has an anchor from a running clock.
			step(t0.Add(-500 * time.Millisecond))
			first := t0.Add(600 * time.Millisecond)
			schedule(t0, first)
			for d := 5 * time.Millisecond; d < 70*time.Millisecond; d += 5 * time.Millisecond {
				step(t0.Add(d))
			}
			schedule(t0.Add(70*time.Millisecond), first.Add(500*time.Millisecond))
			for d := 75 * time.Millisecond; d < 300*time.Millisecond; d += 5 * time.Millisecond {
				step(t0.Add(d))
			}
			if c.Pending() {
				t.Fatal("the anchor is still pending on a running clock")
			}
			for i, s := range starts {
				if want, _ := tc.clock(s.at); math.Abs(s.when-want) > quantum {
					t.Errorf("start %d at context time %.4f, where the context's clock reaches its time at %.4f", i, s.when, want)
				}
			}
			if gap := starts[1].when - starts[0].when; math.Abs(gap-0.5) > 1e-9 {
				t.Errorf("starts %.4fs apart, want 0.5s", gap)
			}
		})
	}
}

// coarseClock is the time of a context whose output takes 2048 frames at a time, 42.7 ms at 48 kHz, as Chrome's does on some Linux outputs: it stands at base until start, renders lead buffers at once to fill the output, and then one per buffer's duration, every other one late after its due time, as under load.
func coarseClock(start time.Time, base float64, lead int, late time.Duration) func(time.Time) float64 {
	const buffer = 2048.0 / 48000
	return func(w time.Time) float64 {
		if w.Before(start) {
			return base
		}
		since := w.Sub(start).Seconds()
		n := math.Floor(since / buffer)
		if math.Mod(n, 2) == 1 && since-n*buffer < late.Seconds() {
			n--
		}
		return base + (float64(lead)+n)*buffer
	}
}

// TestAudioClockKeepsSpacingOnACoarseOutput schedules two starts 500 ms apart in different turns, at every phase of an output that takes large buffers, and checks that the anchor holds between them: neither the steps, which come late under load, nor the burst that fills the output is drift.
func TestAudioClockKeepsSpacingOnACoarseOutput(t *testing.T) {
	t0 := time.Unix(1000, 0)
	for _, tc := range []struct {
		name string
		// clock is the context's time, and from and to bound when the first start is scheduled.
		clock    func(time.Time) float64
		from, to time.Duration
	}{
		{"coarse steps", coarseClock(t0, 3, 1, 10*time.Millisecond), 200 * time.Millisecond, 300 * time.Millisecond},
		// The first start is scheduled after the first callback and before the ones that fill the output.
		{"a burst at the start", coarseClock(t0.Add(5*time.Millisecond), 2048.0/48000, 2, 0), 0, 100 * time.Millisecond},
		{"a burst after a resume", coarseClock(t0.Add(5*time.Millisecond), 7, 2, 0), 0, 100 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			worst := 0.0
			for at := tc.from; at < tc.to; at += time.Millisecond {
				for between := time.Millisecond; between < 400*time.Millisecond; between += time.Millisecond {
					var c AudioClock
					w := t0.Add(at)
					first := w.Add(600 * time.Millisecond)
					c.Update(w, tc.clock(w), true)
					when := c.Time(first)
					w = w.Add(between)
					c.Update(w, tc.clock(w), true)
					if off := c.Time(first.Add(500*time.Millisecond)) - when - 0.5; math.Abs(off) > math.Abs(worst) {
						worst = off
					}
				}
			}
			if math.Abs(worst) > 0.001 {
				t.Errorf("starts %.4fs apart, want 0.5s within 1ms", 0.5+worst)
			}
		})
	}
}

// TestAudioClockMovesAfterAStop stops a context's clock between two updates that both find it running, as a suspension and resume in between do, and checks that the next start lands on the clock as it runs now.
func TestAudioClockMovesAfterAStop(t *testing.T) {
	const buffer = 2048.0 / 48000
	t0 := time.Unix(1000, 0)
	for _, stop := range []time.Duration{200 * time.Millisecond, time.Second, time.Hour} {
		var c AudioClock
		c.Update(t0, 3, true)
		w := t0.Add(time.Second + stop)
		clock := coarseClock(t0.Add(stop), 3, 1, 0)
		c.Update(w, clock(w), true)
		at := w.Add(300 * time.Millisecond)
		if got, want := c.Time(at), clock(at); math.Abs(got-want) > buffer {
			t.Errorf("after a stop of %v: a start at context time %.4f, where the clock reaches its time at %.4f", stop, got, want)
		}
	}
}

// TestAudioClockFollowsDrift schedules a start every 500 ms for an hour on a coarse output whose clock runs fast or slow against Go's, and checks that the starts stay near the times the clock reaches and evenly spaced, with no jump.
func TestAudioClockFollowsDrift(t *testing.T) {
	const buffer = 2048.0 / 48000
	t0 := time.Unix(1000, 0)
	for _, ppm := range []float64{-300, -50, 50, 300} {
		var c AudioClock
		last := 0.0
		for d := time.Duration(0); d < time.Hour; d += 500 * time.Millisecond {
			exact := func(d time.Duration) float64 { return 3 + d.Seconds()*(1+ppm/1e6) }
			c.Update(t0.Add(d), math.Floor(exact(d)/buffer)*buffer, true)
			at := d + 600*time.Millisecond
			when := c.Time(t0.Add(at))
			if off := when - exact(at); math.Abs(off) > 0.05+buffer {
				t.Fatalf("%v ppm: the start at %v is %.1f ms from its time", ppm, at, off*1000)
			}
			if d > 0 && math.Abs(when-last-0.5) > 0.001 {
				t.Fatalf("%v ppm: the start at %v is %.4fs after the last, want 0.5s within 1ms", ppm, at, when-last)
			}
			last = when
		}
	}
}
