//go:build android || nsgoandroidhost

package android

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func TestMountGatingAndWireEncodingOfItemTreeOrder(t *testing.T) {
	items := []driver.MountItem{
		{Kind: driver.ItemTreeOrder, ID: 7, Payload: []driver.NodeID{30, 10, 20}},
		{Kind: driver.ItemTreeOrder, ID: 7},
	}

	for _, capable := range []bool{false, true} {
		pipe, err := os.Create(filepath.Join(t.TempDir(), "batches"))
		if err != nil {
			t.Fatal(err)
		}
		s := surface{out: pipe, main: treeView{defaultsSent: true}}
		s.extendedMessages.Store(true)
		s.treeOrderCap.Store(capable)
		s.mount(&s.main, &driver.MountBatch{Root: 1, Items: items})
		if _, err := pipe.Seek(0, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		wire := bufio.NewReader(pipe)
		kind, payload, err := readMessage(wire)
		if err != nil {
			t.Fatal(err)
		}
		pipe.Close()
		if kind != msgBatch {
			t.Fatalf("capable=%t: message kind = %d, want msgBatch (%d)", capable, kind, msgBatch)
		}
		r := reader{buf: payload}
		_ = r.u32()  // surface id
		_ = r.u32()  // root id
		_ = r.byte() // layout animation present (0)
		_ = r.byte() // first flags (0)
		count := int(r.u32())
		if !capable {
			if count != 0 || len(r.buf) != 0 {
				t.Fatalf("legacy runtime received %d items (%d trailing bytes), want 0", count, len(r.buf))
			}
			continue
		}
		if count != 2 {
			t.Fatalf("capable runtime received %d items, want 2", count)
		}
		// Item 0: non-empty order [30, 10, 20].
		if gotKind, gotID := driver.ItemKind(r.byte()), driver.NodeID(r.u32()); gotKind != driver.ItemTreeOrder || gotID != 7 {
			t.Fatalf("item 0 header = (%v, %d), want (ItemTreeOrder, 7)", gotKind, gotID)
		}
		n0 := int(r.u32())
		var got0 []driver.NodeID
		for range n0 {
			got0 = append(got0, driver.NodeID(r.u32()))
		}
		if !slices.Equal(got0, []driver.NodeID{30, 10, 20}) {
			t.Fatalf("item 0 order = %v, want [30 10 20]", got0)
		}
		// Item 1: nil reset (count == 0).
		if gotKind, gotID := driver.ItemKind(r.byte()), driver.NodeID(r.u32()); gotKind != driver.ItemTreeOrder || gotID != 7 {
			t.Fatalf("item 1 header = (%v, %d), want (ItemTreeOrder, 7)", gotKind, gotID)
		}
		if n1 := r.u32(); n1 != 0 {
			t.Fatalf("item 1 nil order count = %d, want 0", n1)
		}
		if len(r.buf) != 0 {
			t.Fatalf("unexpected trailing batch bytes: %d", len(r.buf))
		}
	}
}
