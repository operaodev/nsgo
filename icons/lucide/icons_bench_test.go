package lucide

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

var benchSVGSink *core.SVG

func BenchmarkIconCached(b *testing.B) {
	_ = Search()
	b.ReportAllocs()
	var sink *core.SVG
	for b.Loop() {
		sink = Search()
	}
	benchSVGSink = sink
}
