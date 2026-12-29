//go:build nsgo_nowoff

package driver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Without the decoder a WOFF font is refused with an error that says what brings it back, never read as another font, and fonts that need no decoding still load.
func TestWOFFIsRefusedWithoutItsDecoder(t *testing.T) {
	for _, signature := range []string{"wOFF", "wOF2"} {
		got, err := NormalizeFontData(append([]byte(signature), make([]byte, 64)...))
		if err == nil || got != nil {
			t.Fatalf("%s: NormalizeFontData = %d bytes, %v; want an error", signature, len(got), err)
		}
		for _, want := range []string{"WOFF", "RegisterFont", "resources/"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: error %q does not mention %s", signature, err, want)
			}
		}
	}
	data, err := os.ReadFile(filepath.Join("..", "..", "examples", "gallery", "resources", "fonts", "Go-Smallcaps.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := NormalizeFontData(data); err != nil || len(got) != len(data) {
		t.Fatalf("TrueType: NormalizeFontData = %d bytes, %v; want the %d bytes unchanged", len(got), err, len(data))
	}
}
