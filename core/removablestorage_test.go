package core

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func TestRemovableStorageStartsOnDemandAndReportsAttachDetach(t *testing.T) {
	var pending []func()
	var report func(driver.RemovableStorage)
	started, stopped := 0, 0
	usb1 := RemovableStorageVolume{ID: "usb-1", Name: "BACKUP", Path: "/Volumes/BACKUP"}
	usb2 := RemovableStorageVolume{ID: "usb-2", Name: "CAMERA", Path: "/Volumes/CAMERA", ReadOnly: true}

	root := NewRoot(RootOptions{
		Post: func(fn func()) { pending = append(pending, fn) },
		RemovableStorageWatcher: testRemovableStorageWatcher(func(changed func(driver.RemovableStorage)) (driver.RemovableStorage, func()) {
			started++
			report = changed
			return driver.RemovableStorage{Supported: true, Volumes: []RemovableStorageVolume{usb1}}, func() { stopped++ }
		}),
	})
	tree := NewTree(root, nil)

	pinned := RemovableStorage{Supported: true}
	tree.SetEnvironment(Environment{RemovableStorage: &pinned})
	if started != 0 {
		t.Fatal("reading no removable storage opened a watcher")
	}
	if got := root.Env().RemovableStorage(); !got.Equal(pinned) || got.Present() || started != 0 {
		t.Fatalf("pinned state = %+v, watchers started = %d", got, started)
	}

	child := root.Child()
	var changes []RemovableStorageChange
	child.OnRemovableStorageChange(func(ch RemovableStorageChange) { changes = append(changes, ch) })
	if len(changes) != 0 {
		t.Fatalf("registered callback received an initial event: %+v", changes)
	}

	// Clearing the pinned environment activates the native watcher and delivers usb1.
	tree.SetEnvironment(Environment{})
	if got := root.Env().RemovableStorage(); !got.Supported || !got.Present() || !slices.Equal(got.Volumes, []RemovableStorageVolume{usb1}) || started != 1 {
		t.Fatalf("live state = %+v, watchers started = %d", got, started)
	}
	if len(changes) != 1 || !slices.Equal(changes[0].Attached, []RemovableStorageVolume{usb1}) || len(changes[0].Detached) != 0 {
		t.Fatalf("changes after unpin = %+v", changes)
	}

	emit := func(state RemovableStorage) {
		t.Helper()
		report(state)
		for _, fn := range pending {
			fn()
		}
		pending = nil
	}

	// Duplicate snapshot does not re-fire.
	emit(RemovableStorage{Supported: true, Volumes: []RemovableStorageVolume{usb1}})
	if len(changes) != 1 {
		t.Fatalf("duplicate snapshot fired callback: %+v", changes)
	}

	// Attach second volume (out of order input is normalized).
	emit(RemovableStorage{Supported: true, Volumes: []RemovableStorageVolume{usb2, usb1}})
	if len(changes) != 2 {
		t.Fatalf("attach changes len = %d, want 2", len(changes))
	}
	if !slices.Equal(changes[1].Attached, []RemovableStorageVolume{usb2}) || len(changes[1].Detached) != 0 {
		t.Fatalf("attach change = %+v", changes[1])
	}
	if !slices.Equal(changes[1].Storage.Volumes, []RemovableStorageVolume{usb1, usb2}) {
		t.Fatalf("normalized volumes = %+v", changes[1].Storage.Volumes)
	}

	// Detach first volume.
	emit(RemovableStorage{Supported: true, Volumes: []RemovableStorageVolume{usb2}})
	if len(changes) != 3 {
		t.Fatalf("detach changes len = %d, want 3", len(changes))
	}
	if len(changes[2].Attached) != 0 || !slices.Equal(changes[2].Detached, []RemovableStorageVolume{usb1}) {
		t.Fatalf("detach change = %+v", changes[2])
	}

	// Disposing child unsubscribes it before subsequent changes.
	child.Dispose()
	emit(RemovableStorage{Supported: true})
	if len(changes) != 3 {
		t.Fatalf("disposed scope still received changes: %+v", changes)
	}
	if root.Env().RemovableStorage().Present() {
		t.Fatal("expected Present() == false after detaching all volumes")
	}

	root.Dispose()
	if stopped != 1 {
		t.Fatalf("watcher stopped %d times, want 1", stopped)
	}
}

func TestRemovableStorageDefaultsUnsupported(t *testing.T) {
	root := NewRoot(RootOptions{})
	defer root.Dispose()
	got := root.Env().RemovableStorage()
	if got.Supported || got.Present() || len(got.Volumes) != 0 {
		t.Fatalf("default removable storage = %+v, want unsupported empty", got)
	}
}

func TestRemovableStorageReturnedSnapshotIsIsolated(t *testing.T) {
	vol := RemovableStorageVolume{ID: "v1", Name: "USB", Path: "/Volumes/USB"}
	root := NewRoot(RootOptions{
		RemovableStorageWatcher: testRemovableStorageWatcher(func(func(driver.RemovableStorage)) (driver.RemovableStorage, func()) {
			return driver.RemovableStorage{Supported: true, Volumes: []RemovableStorageVolume{vol}}, nil
		}),
	})
	defer root.Dispose()

	snap := root.Env().RemovableStorage()
	snap.Volumes[0].Name = "MUTATED"
	if got := root.Env().RemovableStorage().Volumes[0].Name; got != "USB" {
		t.Fatalf("mutating returned slice leaked into state: %q", got)
	}
}

func TestRemovableStorageSubscriptionStartsWatcher(t *testing.T) {
	starts := 0
	root := NewRoot(RootOptions{
		RemovableStorageWatcher: testRemovableStorageWatcher(func(func(driver.RemovableStorage)) (driver.RemovableStorage, func()) {
			starts++
			return driver.RemovableStorage{Supported: true}, nil
		}),
	})
	defer root.Dispose()

	changes := 0
	root.OnRemovableStorageChange(func(RemovableStorageChange) { changes++ })
	if starts != 1 || changes != 0 {
		t.Fatalf("subscription started %d watchers and received %d initial changes", starts, changes)
	}
}

type testRemovableStorageWatcher func(changed func(driver.RemovableStorage)) (driver.RemovableStorage, func())

func (w testRemovableStorageWatcher) WatchRemovableStorage(changed func(driver.RemovableStorage)) (driver.RemovableStorage, func()) {
	return w(changed)
}
