//go:build android || nsgoandroidhost

package android

import (
	"bytes"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// The pickers hand Java the extensions with the types, which it cannot look up otherwise.
func TestPickersSendExtensions(t *testing.T) {
	w := &writer{}
	encode(w, &driver.MountBatch{Items: []driver.MountItem{driver.NewPickFilesItem(1, &driver.FilesRequest{Types: []string{".csv"}})}}, false, nil, nil, nil, nil)
	want := &writer{}
	want.u32(2)
	want.str("text/csv")
	want.str(".csv")
	if !bytes.Contains(w.buf, want.buf) {
		t.Error("the batch does not hold text/csv followed by .csv")
	}
}
