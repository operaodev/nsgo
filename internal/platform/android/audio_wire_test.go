//go:build android || nsgoandroidhost

package android

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// TestSoundPoolVolumeStopsAtOne writes a sound playback's volume above 1 as 1, since the native AudioTrack under SoundPool refuses a louder gain and would keep the stream's earlier one, and a volume within 1 as it is.
func TestSoundPoolVolumeStopsAtOne(t *testing.T) {
	for _, c := range []struct {
		command      driver.AudioCommand
		volume, want float32
	}{
		{driver.AudioPlay, 1.3, 1},
		{driver.AudioPlay, 0.4, 0.4},
		{driver.AudioPlaybackSet, driver.MaxSoundVolume, 1},
		{driver.AudioPlaybackSet, 0, 0},
	} {
		var w writer
		writeAudio(&w, 7, &driver.AudioRequest{Command: c.command, Playback: 3, Volume: c.volume, Rate: 1})
		r := reader{buf: w.buf}
		if id, command, playback := r.u32(), driver.AudioCommand(r.byte()), r.u32(); id != 7 || command != c.command || playback != 3 {
			t.Fatalf("header = %d %d %d", id, command, playback)
		}
		if got := r.float(); got != c.want {
			t.Errorf("command %d at volume %g wrote %g, want %g", c.command, c.volume, got, c.want)
		}
	}
}

// TestAudioPlayerTimesKeepMicroseconds reads AudioOpen and AudioSeek as Audio.java does: positions and loop points come in microseconds, or rounded to the nearest millisecond for a runtime without featAudioMicros, such as a classes.dex built before it, and never cut down.
func TestAudioPlayerTimesKeepMicroseconds(t *testing.T) {
	const position, start, end = 2500 * time.Microsecond, 1999 * time.Microsecond, 12*time.Second + 1400*time.Microsecond + 600
	for _, c := range []struct {
		micros               bool
		position, start, end uint64
	}{
		{true, 2500, 1999, 12001401},
		{false, 3, 2, 12001},
	} {
		w := writer{audioMicros: c.micros}
		writeAudio(&w, 7, &driver.AudioRequest{Command: driver.AudioOpen, Volume: .5, Rate: 1, Loop: true,
			ProgressInterval: 250 * time.Millisecond, Position: position, LoopStart: start, LoopEnd: end})
		r := reader{buf: w.buf}
		if id, command, _ := r.u32(), driver.AudioCommand(r.byte()), r.u32(); id != 7 || command != driver.AudioOpen {
			t.Fatalf("header = %d %d", id, command)
		}
		if missing := r.byte(); missing != 1 {
			r.str()
		}
		r.float()
		r.float()
		if loop, _, interval := r.byte(), r.byte(), r.u64(); loop != 1 || interval != 250 {
			t.Fatalf("loop, interval = %d, %d", loop, interval)
		}
		if p, s, e := r.u64(), r.u64(), r.u64(); p != c.position || s != c.start || e != c.end || len(r.buf) != 0 {
			t.Errorf("micros %v: position, loop = %d, %d, %d with %d bytes left, want %d, %d, %d", c.micros, p, s, e, len(r.buf), c.position, c.start, c.end)
		}

		w = writer{audioMicros: c.micros}
		writeAudio(&w, 7, &driver.AudioRequest{Command: driver.AudioSeek, Position: start})
		r = reader{buf: w.buf[9:]}
		if p := r.u64(); p != c.start || len(r.buf) != 0 {
			t.Errorf("micros %v: seek = %d with %d bytes left, want %d", c.micros, p, len(r.buf), c.start)
		}
	}
}
