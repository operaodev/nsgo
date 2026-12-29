//go:build (android || nsgoandroidhost) && !nsgo_nohost

package android

import (
	"bufio"
	"bytes"
	"errors"
	"slices"
	"testing"
)

// The host's error listener and its stopped listener hear by parts of their own, so a failure the app outlives never reads as its end.
func TestHostHearsStopsApartFromErrors(t *testing.T) {
	var sent [][]byte
	s := newSurface(nil, folderTestPipe{write: func(p []byte) (int, error) {
		sent = append(sent, bytes.Clone(p))
		return len(p), nil
	}})
	opts := s.hostOptions()
	opts.OnError(errors.New("a handler"))
	opts.OnStopped(errors.New("the engine"))
	var got []string
	in := bufio.NewReader(bytes.NewReader(slices.Concat(sent...)))
	var scratch []byte
	for range 2 {
		kind, payload, err := readMessageInto(in, &scratch)
		if err != nil {
			t.Fatal(err)
		}
		r := reader{payload}
		part := r.byte()
		if kind != msgHostCall || part != callError && part != callStopped {
			t.Fatalf("sent kind %d part %d", kind, part)
		}
		got = append(got, map[byte]string{callError: "error: ", callStopped: "stopped: "}[part]+r.str())
	}
	if want := []string{"error: a handler", "stopped: the engine"}; !slices.Equal(got, want) {
		t.Errorf("the host heard %q, want %q", got, want)
	}
}
