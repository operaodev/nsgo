package android

import (
	"strings"
	"testing"
)

// playerSources are the runtime's classes that testdata/monoplayer runs.
var playerSources = []string{"PlayerEngine", "DecodedPlayer", "MediaEngine", "AudioPlayer"}

// TestDecodedPlayerMixesMono runs the engine of Android's mono players, which MediaPlayer cannot mix down, on PCM through fake codecs: with mono on, every frame reaching the track carries the average of its channels.
func TestDecodedPlayerMixesMono(t *testing.T) {
	out := runJavaAlgorithm(t, "monoplayer", "DecodedPlayerCheck", nil, playerSources...)
	if got := strings.TrimSpace(string(out)); got != "ok" {
		t.Fatalf("DecodedPlayerCheck printed %q", got)
	}
}

// TestAudioPlayerKeepsMicroseconds runs the runtime's player on both engines: a loop on DecodedPlayer starts over at the output frame nearest its LoopStart, and MediaPlayer, which takes milliseconds, gets every position rounded to the nearest and loops no earlier than LoopEnd.
func TestAudioPlayerKeepsMicroseconds(t *testing.T) {
	out := runJavaAlgorithm(t, "monoplayer", "AudioPlayerCheck", nil, playerSources...)
	if got := strings.TrimSpace(string(out)); got != "ok" {
		t.Fatalf("AudioPlayerCheck printed %q", got)
	}
}
