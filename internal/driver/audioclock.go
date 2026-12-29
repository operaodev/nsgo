package driver

import (
	"math"
	"time"
)

// How far, in seconds, a context's currentTime strays from an AudioClock's anchor.
const (
	// audioClockSteps is what the steps of render callbacks account for.
	audioClockSteps = 0.05
	// audioClockStopped is how far behind currentTime falls only when it stopped.
	audioClockStopped = 0.1
	// audioClockAhead is farther than an output that fills its buffers runs ahead.
	audioClockAhead = 0.25
	// maxAudioClockSlew is how fast the anchor follows a drift, in seconds a second: far more than clocks drift, and half a millisecond between starts 500 ms apart.
	maxAudioClockSlew = 0.001
)

// AudioClock anchors a Web Audio context's clock, its currentTime, to the Go clock, for the backends that schedule an AudioPlay's StartAt on it: the web's and mini games'. currentTime advances a render callback at a time, so starts scheduled in different turns keep their spacing only on an anchor that holds between them.
//
// What currentTime strays from the anchor by tells what happened. An output with large buffers steps it by as much as 43 ms or more, late under load, and one that starts fills its buffers in a burst, which leaves currentTime ahead for good: neither calls for moving starts, as the burst waits in the output. So a stray too large for steps only leads the anchor after it by maxAudioClockSlew, which follows a drifting clock without an audible shift. Only a stop puts currentTime far behind, and no burst puts it far ahead: past those limits the anchor jumps to currentTime. The limits are fixed because a mini game's host may not report its buffer size.
//
// A context can report running before its clock starts, as Chrome renders only once a source plays, and a suspended or resumed one stands still until it renders again. An anchor taken on that stopped clock would move once the clock starts, the stop looking like drift, and shift a later start against an earlier one by the time the clock stood still. So a schedule on a stopped clock takes a pending anchor, which holds until the clock runs past it; the backend then moves the starts it scheduled on the pending anchor to their times on the running clock.
type AudioClock struct {
	// goAt is when the last Update was, and at the context's time then on the anchor.
	goAt    time.Time
	at      float64
	pending bool
}

// Update anchors the clock at now, when the context's currentTime is current and running says whether its state is running, and reports whether a pending anchor gave way to the running clock: the starts scheduled while Pending then move to Time of their own times.
func (c *AudioClock) Update(now time.Time, current float64, running bool) (started bool) {
	switch {
	case c.pending:
		if running && current > c.at {
			c.goAt, c.at, c.pending = now, current, false
			return true
		}
	case !running || current <= 0:
		c.goAt, c.at, c.pending = now, current, true
	case c.goAt.IsZero():
		c.goAt, c.at = now, current
	default:
		at := c.Time(now)
		switch stray := current - at; {
		case stray < -audioClockStopped || stray > audioClockAhead:
			at = current
		case math.Abs(stray) > audioClockSteps:
			slew := maxAudioClockSlew * now.Sub(c.goAt).Seconds()
			at += min(max(stray, -slew), slew)
		}
		c.goAt, c.at = now, at
	}
	return false
}

// Time is the context's time for t on the Go clock, as of the last Update.
func (c *AudioClock) Time(t time.Time) float64 { return c.at + t.Sub(c.goAt).Seconds() }

// Pending reports whether the anchor was taken on a stopped clock that has not run since.
func (c *AudioClock) Pending() bool { return c.pending }
