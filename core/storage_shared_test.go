package core

import (
	"errors"
	"maps"
	"slices"
	"testing"
	"testing/synctest"
)

// sharedBackend keeps entries another tab changes too: elsewhere changes them
// behind the store's back, and report delivers the browser's event.
type sharedBackend struct {
	kept    map[string]string
	loads   int
	loadErr error
	readErr error
	changed func(keys ...string)
}

func (b *sharedBackend) Load() (map[string]string, error) {
	b.loads++
	return maps.Clone(b.kept), b.loadErr
}

func (b *sharedBackend) Write(c StorageChange) {
	switch c.Op {
	case StorageSet:
		b.kept[c.Key] = c.Value
	case StorageRemove:
		delete(b.kept, c.Key)
	case StorageClear:
		clear(b.kept)
	}
}

func (b *sharedBackend) Watch(changed func(keys ...string)) { b.changed = changed }

func (b *sharedBackend) Read(key string) (string, bool, error) {
	v, ok := b.kept[key]
	return v, ok, b.readErr
}

// report tells the store of keys and waits until it has read them.
func (b *sharedBackend) report(g *graph, keys ...string) {
	b.changed(keys...)
	synctest.Wait()
	g.drain()
}

func TestStorageFollowsChangesMadeElsewhere(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &sharedBackend{kept: map[string]string{"k": "old", "same": "x", "gone": "y"}}
		store := NewStoreWithQuota(b, 40)
		g := newGraph(store)
		s := g.root.Storage()
		var seen []string
		var same, keys int
		g.root.Effect(func() { v, _ := s.GetItem("k"); seen = append(seen, v) })
		g.root.Effect(func() { s.GetItem("same"); same++ })
		g.root.Effect(func() { s.Keys(); keys++ })

		// The store answers from memory until the backend reports.
		b.kept["k"] = "new"
		if v, _ := s.GetItem("k"); v != "old" {
			t.Fatalf("before the report k = %q", v)
		}
		b.report(g, "k")
		if v, _ := s.GetItem("k"); v != "new" {
			t.Fatalf("after the report k = %q", v)
		}
		// A merge now keeps the other tab's change.
		v, _ := s.GetItem("k")
		if err := s.SetItem("k", v+"+mine"); err != nil {
			t.Fatal(err)
		}
		if b.kept["k"] != "new+mine" {
			t.Fatalf("merged k = %q", b.kept["k"])
		}

		// A key removed elsewhere goes.
		delete(b.kept, "gone")
		b.report(g, "gone")
		if _, ok := s.GetItem("gone"); ok {
			t.Fatal("a key removed elsewhere is still there")
		}

		// A report without keys, a cleared storage, loads every entry again.
		clear(b.kept)
		b.kept["same"] = "x"
		b.report(g)
		if got := s.Keys(); !slices.Equal(got, []string{"same"}) || b.loads != 2 {
			t.Fatalf("keys = %v after %d loads", got, b.loads)
		}
		if want := []string{"old", "new", "new+mine", ""}; !slices.Equal(seen, want) {
			t.Fatalf("k's reader saw %q, want %q", seen, want)
		}
		if same != 1 {
			t.Fatalf("the reader of an unchanged key ran %d times", same)
		}
		if keys != 5 {
			t.Fatalf("the reader of the keys ran %d times, want 5", keys)
		}
		if want := len("same") + len("x"); store.bytes != want {
			t.Fatalf("bytes = %d, want %d", store.bytes, want)
		}
	})
}

// The report of another tab's change can arrive after this tab wrote the key.
func TestStorageLateReportKeepsLaterLocalWrite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &sharedBackend{kept: map[string]string{}}
		g := newGraph(NewStore(b))
		s := g.root.Storage()
		s.Keys()
		runs := 0
		b.kept["k"] = "theirs"
		if err := s.SetItem("k", "mine"); err != nil {
			t.Fatal(err)
		}
		g.root.Effect(func() { s.GetItem("k"); runs++ })
		b.report(g, "k")
		if v, _ := s.GetItem("k"); v != "mine" || runs != 1 {
			t.Fatalf("k = %q after %d runs, want the local value and no rerun", v, runs)
		}
		// What this tab removed since stays removed.
		s.RemoveItem("k")
		b.report(g, "k")
		if v, ok := s.GetItem("k"); ok {
			t.Fatalf("a removed key came back as %q", v)
		}
	})
}

func TestStorageUnreadableReportKeepsEntries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &sharedBackend{kept: map[string]string{"k": "1"}}
		g := newGraph(NewStore(b))
		s := g.root.Storage()
		s.Keys()
		b.kept["k"] = "2"
		b.readErr, b.loadErr = errors.New("unreadable"), errors.New("unreadable")
		b.report(g, "k")
		b.report(g)
		if v, _ := s.GetItem("k"); v != "1" || s.Err() != nil {
			t.Fatalf("k = %q, Err = %v", v, s.Err())
		}
		b.readErr = nil
		b.report(g, "k")
		if v, _ := s.GetItem("k"); v != "2" {
			t.Fatalf("k = %q once readable", v)
		}

		// A storage that never loaded stays unreadable.
		failed := &sharedBackend{loadErr: errors.New("denied")}
		fg := newGraph(NewStore(failed))
		fs := fg.root.Storage()
		fs.Keys()
		failed.loadErr, failed.kept = nil, map[string]string{"k": "1"}
		failed.report(fg, "k")
		if _, ok := fs.GetItem("k"); ok || fs.Err() == nil {
			t.Fatal("a report revived a storage that could not be loaded")
		}
	})
}

func TestPersistedFollowsChangesMadeElsewhere(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &sharedBackend{kept: map[string]string{}}
		g := newGraph(NewStore(b))
		n := NewPersisted(g.root, "n", 7, PersistOptions{})
		var seen []int
		g.root.Effect(func() { seen = append(seen, n.Get()) })
		b.kept["n"] = `{"version":0,"value":3}`
		b.report(g, "n")
		if err := n.Update(func(v int) int { return v + 1 }); err != nil {
			t.Fatal(err)
		}
		// A value that does not decode reads as the default and stays kept.
		b.kept["n"] = `{"version":0,"value":"three"}`
		b.report(g, "n")
		if want := []int{7, 3, 4, 7}; !slices.Equal(seen, want) || n.Err() == nil {
			t.Fatalf("saw %v, want %v; Err = %v", seen, want, n.Err())
		}
		if b.kept["n"] != `{"version":0,"value":"three"}` {
			t.Fatalf("kept = %s", b.kept["n"])
		}
	})
}
