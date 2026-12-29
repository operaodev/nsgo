//go:build android || nsgoandroidhost

package android

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// TestMountSendsClipboardWritesByTheirFeature checks that a runtime that negotiated featClipboard gets text writes and clears as extClipboard messages, and one that did not keeps the plain write in the batch and never hears of the clear, which it would refuse.
func TestMountSendsClipboardWritesByTheirFeature(t *testing.T) {
	items := []driver.MountItem{
		{Kind: driver.ItemSetClipboard, Value: "s3cret", On: true},
		{Kind: driver.ItemClearClipboard, Value: "older"},
	}
	for _, negotiated := range []bool{true, false} {
		pipe, err := os.Create(filepath.Join(t.TempDir(), "batches"))
		if err != nil {
			t.Fatal(err)
		}
		s := surface{out: pipe, main: treeView{defaultsSent: true}}
		s.extendedMessages.Store(true)
		if negotiated {
			s.protocolFeatures.Store(featClipboard)
		}
		s.mount(&s.main, &driver.MountBatch{Root: 1, Items: items})
		if _, err := pipe.Seek(0, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		wire := bufio.NewReader(pipe)
		var clips []byte
		batchItems := -1
		for {
			kind, payload, err := readMessage(wire)
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			r := reader{buf: payload}
			switch kind {
			case msgExtended:
				if r.byte() != extClipboard {
					continue
				}
				op, flags, text := r.byte(), r.byte(), r.str()
				clips = append(clips, op)
				if op == clipboardSet && (flags != 1 || text != "s3cret") || op == clipboardClear && text != "older" {
					t.Errorf("negotiated %t: extClipboard op %d flags %d text %q", negotiated, op, flags, text)
				}
			case msgBatch:
				r.u32()
				r.u32()
				r.byte()
				r.byte()
				batchItems = int(r.u32())
			}
		}
		pipe.Close()
		if negotiated && (len(clips) != 2 || clips[0] != clipboardSet || clips[1] != clipboardClear || batchItems > 0) {
			t.Errorf("negotiated: extClipboard ops %v, %d batch items; want set then clear and none in the batch", clips, batchItems)
		}
		if !negotiated && (len(clips) != 0 || batchItems != 1) {
			t.Errorf("not negotiated: extClipboard ops %v, %d batch items; want none and the write in the batch", clips, batchItems)
		}
	}
}

// TestMountKeepsTheLastClipboardWrite checks that the commit's last clipboard write is the one the runtime applies last: text written after an image goes after the batch that carries the image, and text written before one goes ahead of it.
func TestMountKeepsTheLastClipboardWrite(t *testing.T) {
	image := driver.MountItem{Kind: driver.ItemSetClipboardImage, Payload: []byte{0x89, 'P', 'N', 'G'}}
	text := driver.MountItem{Kind: driver.ItemSetClipboard, Value: "s3cret", On: true}
	for _, tc := range []struct {
		name  string
		items []driver.MountItem
		want  string
	}{
		{"text last", []driver.MountItem{image, text}, "batch,clip"},
		{"image last", []driver.MountItem{text, image}, "clip,batch"},
	} {
		pipe, err := os.Create(filepath.Join(t.TempDir(), "batches"))
		if err != nil {
			t.Fatal(err)
		}
		s := surface{out: pipe, main: treeView{defaultsSent: true}}
		s.extendedMessages.Store(true)
		s.protocolFeatures.Store(featClipboard)
		s.mount(&s.main, &driver.MountBatch{Root: 1, Items: tc.items})
		if _, err := pipe.Seek(0, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		wire := bufio.NewReader(pipe)
		var order []string
		for {
			kind, payload, err := readMessage(wire)
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			r := reader{buf: payload}
			switch {
			case kind == msgExtended && r.byte() == extClipboard:
				order = append(order, "clip")
			case kind == msgBatch:
				order = append(order, "batch")
			}
		}
		pipe.Close()
		if got := strings.Join(order, ","); got != tc.want {
			t.Errorf("%s: messages %s, want %s", tc.name, got, tc.want)
		}
	}
}

// TestMountClipboardWriteReplyCapability checks that ItemSetClipboard's Count travels on extClipboard only when the runtime advertised capClipboardWriteResult, keeping older prebuilt runtimes on the prior wire format.
func TestMountClipboardWriteReplyCapability(t *testing.T) {
	items := []driver.MountItem{
		{Kind: driver.ItemSetClipboard, Count: 42, Value: "copied", Payload: "<b>copied</b>", On: true},
		{Kind: driver.ItemSetClipboard, Value: "fire-and-forget"},
	}
	for _, capable := range []bool{false, true} {
		pipe, err := os.Create(filepath.Join(t.TempDir(), "batches"))
		if err != nil {
			t.Fatal(err)
		}
		s := surface{out: pipe, main: treeView{id: 3, defaultsSent: true}}
		s.extendedMessages.Store(true)
		s.protocolFeatures.Store(featClipboard)
		s.clipboardWriteResultCap.Store(capable)
		if err := s.mount(&s.main, &driver.MountBatch{Root: 1, Items: items}); err != nil {
			t.Fatal(err)
		}
		if _, err := pipe.Seek(0, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		wire := bufio.NewReader(pipe)
		var seen int
		for {
			kind, payload, err := readMessage(wire)
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			r := reader{buf: payload}
			if kind != msgExtended || r.byte() != extClipboard {
				continue
			}
			op, flags, text := r.byte(), r.byte(), r.str()
			var html string
			if flags&2 != 0 {
				html = r.str()
			}
			switch seen {
			case 0:
				if op != clipboardSet || text != "copied" || html != "<b>copied</b>" {
					t.Fatalf("capable=%v first write: op=%d flags=%#x text=%q html=%q", capable, op, flags, text, html)
				}
				if capable {
					if flags != 1|2|4 {
						t.Fatalf("capable=true first flags=%#x, want 0x7", flags)
					}
					if surf, count := r.u32(), r.u32(); surf != 3 || count != 42 || len(r.buf) != 0 {
						t.Fatalf("capable=true reply tail: surf=%d count=%d rem=%d", surf, count, len(r.buf))
					}
				} else if flags != 1|2 || len(r.buf) != 0 {
					t.Fatalf("capable=false first flags=%#x rem=%d, want 0x3 and 0 trailing bytes", flags, len(r.buf))
				}
			case 1:
				if op != clipboardSet || flags != 0 || text != "fire-and-forget" || len(r.buf) != 0 {
					t.Fatalf("capable=%v second write without Count: op=%d flags=%#x text=%q rem=%d", capable, op, flags, text, len(r.buf))
				}
			}
			seen++
		}
		pipe.Close()
		if seen != 2 {
			t.Fatalf("capable=%v saw %d extClipboard messages, want 2", capable, seen)
		}
	}
}
