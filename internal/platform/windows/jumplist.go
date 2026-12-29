//go:build windows

package windows

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"sync"
	"syscall"
	"unsafe"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/logging"
)

// The app's Jump List (core.Scope.SetDockMenu, nsgo.yaml shortcuts and
// core.SetShortcuts) and recent documents (core.Scope.AddRecentFile).

var (
	setCurrentProcessExplicitAppUserModelID = shell32.NewProc("SetCurrentProcessExplicitAppUserModelID")
	shAddToRecentDocs                       = shell32.NewProc("SHAddToRecentDocs")

	clsidDestinationList         = parseGUID("77f10cf0-3db5-4966-b520-b7c54fd35ed6")
	iidCustomDestinationList     = parseGUID("6332debf-87b5-4670-90c0-5e57b408a49e")
	clsidApplicationDestinations = parseGUID("86c14003-4d6b-4ef3-a7b4-0506663b2e68")
	iidApplicationDestinations   = parseGUID("12337d35-94c6-48a0-bce7-6a9c69d4d600")
	clsidObjectCollection        = parseGUID("2d3468c1-36a7-43b6-ac24-d3f02fd9607a")
	iidObjectCollection          = parseGUID("5632b1a4-e38a-400a-928a-d4cd63230295")
	iidObjectArray               = parseGUID("92ca9dcd-5622-4bba-a805-5e9f541bd8c9")
	pkeyTitle                    = propertyKey{fmtid: parseGUID("f29f85e0-4ff9-1068-ab91-08002b27b3d9"), pid: 2}
	pkeyIsDestListSeparator      = propertyKey{fmtid: parseGUID("9f4c2855-9f79-4b39-a8d0-e1d42de1d5f3"), pid: 6}
)

const (
	// ICustomDestinationList, IApplicationDestinations, IObjectCollection and IShellLinkW methods after IUnknown.
	destinationListSetAppID            = 3
	destinationListBeginList           = 4
	destinationListAppendKnownCategory = 6
	destinationListAddUserTasks        = 7
	destinationListCommitList          = 8
	destinationListDeleteList          = 10
	destinationListAbortList           = 11
	applicationDestinationsSetAppID    = 3
	applicationDestinationsRemoveAll   = 5
	objectCollectionAddObject          = 5
	shellLinkSetDescription            = 7
	shellLinkSetArguments              = 11
	shellLinkSetIconLocation           = 17
	shellLinkSetPath                   = 20

	knownCategoryRecent = 2 // KDC_RECENT
	shardPathW          = 3 // SHARD_PATHW
)

// jumpTasks are the app icon menu's entries the Jump List was written from last.
var jumpTasks []driver.MenuEntry

type jumpListRequest struct {
	fn   func() error
	done chan error
}

type jumpListService struct {
	appID    string
	testMode bool
	requests chan jumpListRequest
	closed   chan struct{}

	mu          sync.Mutex
	dockEntries []driver.MenuEntry
	static      []driver.AppShortcut
	dynamic     []driver.AppShortcut
	ended       bool
}

var (
	activeJumpListMu sync.Mutex
	activeJumpList   *jumpListService
)

// setProcessAppUserModelID gives the process the app's AppUserModelID, which the installer stamps on the Start menu shortcut and toasts use, so the taskbar button, the shortcut and the Jump List are the one app's, though it was started from its exe. An app without an ID keeps the one Windows makes from its exe's path.
func setProcessAppUserModelID(id string) {
	if id == "" {
		return
	}
	if hr, _, _ := setCurrentProcessExplicitAppUserModelID.Call(uintptr(unsafe.Pointer(wide(id)))); failed(hr) {
		logging.Errorf("nsgo: SetCurrentProcessExplicitAppUserModelID: %#x", uint32(hr))
	}
}

// startJumpListShortcuts starts a dedicated STA COM worker for Jump List updates
// and connects core.SetShortcuts when ICustomDestinationList is available.
func startJumpListShortcuts(appID string, static []driver.AppShortcut, testMode bool) func() {
	svc := &jumpListService{
		appID:    appID,
		testMode: testMode,
		requests: make(chan jumpListRequest, 8),
		closed:   make(chan struct{}),
		static:   slices.Clone(static),
	}
	ready := make(chan bool, 1)
	stopped := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer close(stopped)
		hr := callOleInitialize()
		if !failed(hr) {
			defer callOleUninitialize()
		}
		probe := newCOMObjectQuiet(&clsidDestinationList, &iidCustomDestinationList)
		if probe == nil {
			ready <- false
			return
		}
		probe.release()
		ready <- true
		// After ready, so the list's file does not hold up the first frame; requests wait for it, so what the app sets comes last.
		if !testMode {
			seedStaticJumpList(appID, svc.static)
		}
		for {
			select {
			case req := <-svc.requests:
				req.done <- req.fn()
			case <-svc.closed:
				return
			}
		}
	}()

	if !<-ready {
		return func() {}
	}

	activeJumpListMu.Lock()
	activeJumpList = svc
	activeJumpListMu.Unlock()

	host := &driver.AppShortcutsHost{
		Set: svc.setDynamic,
	}
	driver.ConnectAppShortcuts(host)

	var once sync.Once
	return func() {
		once.Do(func() {
			if driver.CurrentAppShortcutsHost() == host {
				driver.ConnectAppShortcuts(nil)
			}
			activeJumpListMu.Lock()
			if activeJumpList == svc {
				activeJumpList = nil
			}
			activeJumpListMu.Unlock()

			svc.mu.Lock()
			svc.ended = true
			svc.mu.Unlock()
			close(svc.closed)
			<-stopped
		})
	}
}

func (s *jumpListService) do(fn func() error) error {
	s.mu.Lock()
	if s.ended {
		s.mu.Unlock()
		return driver.ErrShortcutsUnavailable
	}
	s.mu.Unlock()

	done := make(chan error, 1)
	select {
	case s.requests <- jumpListRequest{fn: fn, done: done}:
	case <-s.closed:
		return driver.ErrShortcutsUnavailable
	}
	select {
	case err := <-done:
		return err
	case <-s.closed:
		return driver.ErrShortcutsUnavailable
	}
}

func (s *jumpListService) syncLocked() error {
	tasks := planJumpListTasks(s.dockEntries, s.static, s.dynamic)
	if s.testMode {
		return nil
	}
	return commitJumpList(s.appID, tasks)
}

func (s *jumpListService) setDynamic(shortcuts []driver.AppShortcut) error {
	cloned := slices.Clone(shortcuts)
	return s.do(func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.dynamic = cloned
		return s.syncLocked()
	})
}

func (s *jumpListService) setDockEntries(entries []driver.MenuEntry) {
	cloned := slices.Clone(entries)
	_ = s.do(func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.dockEntries = cloned
		return s.syncLocked()
	})
}

// setDockMenu writes the app's Jump List: the top-level actions of entries as
// tasks alongside any static or dynamic app shortcuts, and the Recent category
// of the documents AddRecentFile noted.
func (w *window) setDockMenu(entries []driver.MenuEntry) {
	jumpTasks = entries
	if w.opts.test != nil {
		return
	}
	activeJumpListMu.Lock()
	svc := activeJumpList
	activeJumpListMu.Unlock()
	if svc != nil {
		svc.setDockEntries(entries)
		return
	}
	_ = commitJumpList(w.opts.ID, planJumpListTasks(entries, nil, nil))
}

// seedStaticJumpList writes nsgo.yaml's static shortcuts, if any, as the app
// starts and during installer registration (--nsgo-register-toast), so the
// Start menu shortcut has its Jump List tasks before the first launch.
func seedStaticJumpList(appID string, static []driver.AppShortcut) {
	if len(static) == 0 {
		return
	}
	_ = commitJumpList(appID, planJumpListTasks(nil, static, nil))
}

// deleteJumpList removes any custom Jump List stored for appID (such as during
// --nsgo-unregister-toast on uninstall).
func deleteJumpList(appID string) {
	_ = commitJumpList(appID, nil)
}

// commitJumpList writes tasks to ICustomDestinationList (with KDC_RECENT), or
// deletes the app's list, which an earlier run may have left, when tasks is empty.
func commitJumpList(appID string, tasks []jumpListTask) error {
	list := newCOMObject(&clsidDestinationList, &iidCustomDestinationList)
	if list == nil {
		return driver.ErrShortcutsUnavailable
	}
	defer list.release()

	var appIDWide *uint16
	if appID != "" {
		appIDWide = wide(appID)
		if hr := list.call(destinationListSetAppID, uintptr(unsafe.Pointer(appIDWide))); failed(hr) {
			logging.Errorf("nsgo: Jump List: SetAppID: %#x", uint32(hr))
			return fmt.Errorf("Jump List SetAppID: %#x", uint32(hr))
		}
	}
	if len(tasks) == 0 {
		if hr := list.call(destinationListDeleteList, uintptr(unsafe.Pointer(appIDWide))); failed(hr) && uint32(hr) != 0x80070002 { // ERROR_FILE_NOT_FOUND: no list to delete
			logging.Errorf("nsgo: Jump List: DeleteList: %#x", uint32(hr))
			return fmt.Errorf("Jump List DeleteList: %#x", uint32(hr))
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		logging.Errorf("nsgo: Jump List: %v", err)
		return err
	}
	var slots uint32
	var removed *comObject
	if hr := list.call(destinationListBeginList, uintptr(unsafe.Pointer(&slots)), uintptr(unsafe.Pointer(&iidObjectArray)), uintptr(unsafe.Pointer(&removed))); failed(hr) {
		logging.Errorf("nsgo: Jump List: BeginList: %#x", uint32(hr))
		return fmt.Errorf("Jump List BeginList: %#x", uint32(hr))
	}
	removed.release()
	collection := newCOMObject(&clsidObjectCollection, &iidObjectCollection)
	if collection == nil {
		list.call(destinationListAbortList)
		return fmt.Errorf("Jump List ObjectCollection unavailable")
	}
	defer collection.release()
	for _, t := range tasks {
		var link *comObject
		if t.Separator {
			link = separatorLink()
		} else {
			link = jumpTaskLink(exe, t)
		}
		if link != nil {
			collection.call(objectCollectionAddObject, link.ptr())
			link.release()
		}
	}
	// It fails while the app is registered for no file type, and the list goes without the category.
	list.call(destinationListAppendKnownCategory, knownCategoryRecent)
	step, hr := "AddUserTasks", list.call(destinationListAddUserTasks, collection.ptr())
	if !failed(hr) {
		step, hr = "CommitList", list.call(destinationListCommitList)
	}
	if failed(hr) {
		logging.Errorf("nsgo: Jump List: %s: %#x", step, uint32(hr))
		list.call(destinationListAbortList)
		return fmt.Errorf("Jump List %s: %#x", step, uint32(hr))
	}
	return nil
}

// jumpTaskLink returns a shell link that starts exe with task.Argument, titled
// task.Title with optional tooltip task.Description and the exe's icon.
func jumpTaskLink(exe string, task jumpListTask) *comObject {
	link := newCOMObject(&clsidShellLink, &iidShellLink)
	if link == nil {
		return nil
	}
	store := link.query(&iidPropertyStore)
	if store == nil {
		link.release()
		return nil
	}
	defer store.release()
	path, args, title := wide(exe), wide(syscall.EscapeArg(task.Argument)), wide(task.Title)
	// A task shows its link's System.Title.
	titleVariant := propVariant{vt: 31, value: unsafe.Pointer(title)} // VT_LPWSTR
	ok := !failed(link.call(shellLinkSetPath, uintptr(unsafe.Pointer(path)))) &&
		!failed(link.call(shellLinkSetArguments, uintptr(unsafe.Pointer(args)))) &&
		!failed(link.call(shellLinkSetIconLocation, uintptr(unsafe.Pointer(path)), 0)) &&
		(task.Description == "" || !failed(link.call(shellLinkSetDescription, uintptr(unsafe.Pointer(wide(task.Description)))))) &&
		!failed(store.call(propertyStoreSetValue, uintptr(unsafe.Pointer(&pkeyTitle)), uintptr(unsafe.Pointer(&titleVariant)))) &&
		!failed(store.call(propertyStoreCommit))
	if !ok {
		link.release()
		return nil
	}
	return link
}

// separatorLink returns an IShellLinkW marked with System.AppUserModel.IsDestListSeparator.
func separatorLink() *comObject {
	link := newCOMObject(&clsidShellLink, &iidShellLink)
	if link == nil {
		return nil
	}
	store := link.query(&iidPropertyStore)
	if store == nil {
		link.release()
		return nil
	}
	defer store.release()
	sepVariant := propVariantInt64{vt: 11, value: 0xffff} // VT_BOOL, VARIANT_TRUE
	if failed(store.call(propertyStoreSetValue, uintptr(unsafe.Pointer(&pkeyIsDestListSeparator)), uintptr(unsafe.Pointer(&sepVariant)))) ||
		failed(store.call(propertyStoreCommit)) {
		link.release()
		return nil
	}
	return link
}

// recentFile adds path to the documents the shell keeps as recent, which the Jump List's Recent category shows for the file types the app is registered for, or forgets the app's when clearRecent, leaving other apps'.
func (w *window) recentFile(path string, clearRecent bool) {
	if w.opts.test != nil {
		return
	}
	if !clearRecent {
		shAddToRecentDocs.Call(shardPathW, uintptr(unsafe.Pointer(wide(path))))
		return
	}
	dests := newCOMObject(&clsidApplicationDestinations, &iidApplicationDestinations)
	if dests == nil {
		return
	}
	defer dests.release()
	if w.opts.ID != "" {
		if hr := dests.call(applicationDestinationsSetAppID, uintptr(unsafe.Pointer(wide(w.opts.ID)))); failed(hr) {
			logging.Errorf("nsgo: recent documents: SetAppID: %#x", uint32(hr))
			return
		}
	}
	dests.call(applicationDestinationsRemoveAll)
}

func newCOMObjectQuiet(clsid, iid *guid) *comObject {
	var object *comObject
	hr, _, _ := coCreateInstance.Call(uintptr(unsafe.Pointer(clsid)), 0, clsctxInprocServer,
		uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&object)))
	if failed(hr) {
		return nil
	}
	return object
}

func newCOMObject(clsid, iid *guid) *comObject {
	var object *comObject
	hr, _, _ := coCreateInstance.Call(uintptr(unsafe.Pointer(clsid)), 0, clsctxInprocServer,
		uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&object)))
	if failed(hr) {
		logging.Errorf("nsgo: CoCreateInstance: %#x", uint32(hr))
		return nil
	}
	return object
}
