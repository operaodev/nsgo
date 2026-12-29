//go:build linux && !android

package linux

import (
	"fmt"
	"slices"
	"sync"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// launcherMenu is the app's quicklist on the same connection that emits its
// LauncherEntry updates, combining desktop.SetDockMenu items with dynamic
// core.SetShortcuts items (static nsgo.yaml shortcuts are declared directly as
// [Desktop Action] sections in the packaged .desktop file). The root surface
// owns its export, while owner is the surface whose tree hears EventDockMenu.
type launcherMenu struct {
	bus           uintptr
	appID         string
	path          string
	registration  uint32
	watch         uint32
	owner         *window
	dockEntries   []driver.MenuEntry
	shortcuts     []driver.AppShortcut
	shortcutLinks map[int32]string
	menu          dbusMenu
}

var (
	launcherMenuVTable = gDBusInterfaceVTable{}
	cbLauncherChanged  uintptr
	launcherMenuCBOnce sync.Once

	linuxShortcutsMu    sync.Mutex
	linuxShortcutsOwner *window
	linuxShortcutsHost  *driver.AppShortcutsHost
	linuxDynamicItems   []driver.AppShortcut
)

func ensureLauncherMenuCallbacks() {
	launcherMenuCBOnce.Do(func() {
		launcherMenuVTable = gDBusInterfaceVTable{
			MethodCall:  newCallback(launcherMenuMethod),
			GetProperty: newCallback(launcherMenuProperty),
		}
		cbLauncherChanged = newCallback(launcherChanged)
	})
}

func (w *window) launcherRoot() *window {
	for w.opener != nil {
		w = w.opener
	}
	return w
}

// startAppShortcuts connects core.SetShortcuts on Linux when the app has an ID
// and a session D-Bus connection on which com.canonical.Unity.LauncherEntry
// quicklists can be exported.
func (w *window) startAppShortcuts() {
	if !w.primary || w.embedded || w.opts.ID == "" {
		return
	}
	trayBind()
	if sessionBus() == 0 {
		return
	}
	host := &driver.AppShortcutsHost{
		Set: setLinuxAppShortcuts,
	}
	linuxShortcutsMu.Lock()
	linuxShortcutsOwner = w
	linuxShortcutsHost = host
	linuxDynamicItems = nil
	linuxShortcutsMu.Unlock()
	driver.ConnectAppShortcuts(host)
}

func (w *window) stopAppShortcuts() {
	linuxShortcutsMu.Lock()
	if linuxShortcutsOwner != w {
		linuxShortcutsMu.Unlock()
		return
	}
	host := linuxShortcutsHost
	linuxShortcutsOwner = nil
	linuxShortcutsHost = nil
	linuxDynamicItems = nil
	linuxShortcutsMu.Unlock()
	if driver.CurrentAppShortcutsHost() == host {
		driver.ConnectAppShortcuts(nil)
	}
}

func setLinuxAppShortcuts(shortcuts []driver.AppShortcut) error {
	linuxShortcutsMu.Lock()
	root := linuxShortcutsOwner
	if root == nil || root.closing.Load() {
		linuxShortcutsMu.Unlock()
		return driver.ErrShortcutsUnavailable
	}
	linuxDynamicItems = slices.Clone(shortcuts)
	linuxShortcutsMu.Unlock()

	if onGtkThread() {
		root.syncAppShortcuts()
		return nil
	}
	if !root.post(root.syncAppShortcuts) {
		return driver.ErrShortcutsUnavailable
	}
	return nil
}

func (w *window) syncAppShortcuts() {
	root := w.launcherRoot()
	if root.closing.Load() || root.opts.ID == "" {
		return
	}
	linuxShortcutsMu.Lock()
	if linuxShortcutsOwner != root {
		linuxShortcutsMu.Unlock()
		return
	}
	dynamic := slices.Clone(linuxDynamicItems)
	linuxShortcutsMu.Unlock()

	if len(dynamic) == 0 && root.dockMenu == nil {
		return
	}
	m := root.ensureLauncherMenu()
	if m == nil {
		return
	}
	m.shortcuts = dynamic
	m.rebuild()
}

func (w *window) ensureLauncherMenu() *launcherMenu {
	root := w.launcherRoot()
	if root.closing.Load() || root.opts.ID == "" {
		return nil
	}
	if root.dockMenu != nil {
		return root.dockMenu
	}
	ensureLauncherMenuCallbacks()
	trayBind()
	bus := sessionBus()
	if bus == 0 {
		return nil
	}
	var err uintptr
	if trayNodeInfo == 0 {
		trayNodeInfo = gDBusNodeInfoNewForXML(cstr(trayIntrospection), &err)
		if err != 0 {
			gErrorFree(err)
			return nil
		}
	}
	if trayNodeInfo == 0 {
		return nil
	}
	appID := desktopAppID(root.opts.ID)
	m := &launcherMenu{
		bus:   bus,
		appID: appID,
		path:  fmt.Sprintf("%s/Quicklist%d", launcherEntryPath(appID), root.handle),
	}
	info := gDBusNodeInfoLookupInterface(trayNodeInfo, cstr(trayMenuInterface))
	m.registration = gDBusConnectionRegisterObject(bus, cstr(m.path), info, &launcherMenuVTable, root.handle, 0, &err)
	if err != 0 {
		gErrorFree(err)
	}
	if m.registration == 0 {
		return nil
	}
	// Launchers request the current properties by acquiring this name.
	m.watch = gDBusConnectionSignalSubscribe(bus, cstr("org.freedesktop.DBus"), cstr("org.freedesktop.DBus"),
		cstr("NameOwnerChanged"), cstr("/org/freedesktop/DBus"), cstr("com.canonical.Unity"), 0, cbLauncherChanged, root.handle, 0)
	root.dockMenu = m
	return m
}

func (w *window) setDockMenu(entries []driver.MenuEntry) {
	root := w.launcherRoot()
	if root.closing.Load() || root.opts.ID == "" {
		return
	}
	m := root.ensureLauncherMenu()
	if m == nil {
		return
	}
	if len(entries) == 0 {
		m.owner = nil
		m.dockEntries = nil
	} else {
		m.owner = w
		m.dockEntries = slices.Clone(entries)
	}
	m.rebuild()
}

func (m *launcherMenu) rebuild() {
	combined := make([]driver.MenuEntry, 0, len(m.dockEntries)+len(m.shortcuts)+1)
	combined = append(combined, m.dockEntries...)
	shortcutStart := -1
	if len(m.shortcuts) > 0 {
		if len(combined) > 0 {
			combined = append(combined, driver.MenuEntry{Separator: true})
		}
		shortcutStart = len(combined)
		for _, sc := range m.shortcuts {
			combined = append(combined, driver.MenuEntry{
				Label:  sc.Title,
				Symbol: sc.Icon,
			})
		}
	}
	m.menu.set(combined)
	m.shortcutLinks = nil
	if shortcutStart >= 0 {
		m.shortcutLinks = make(map[int32]string, len(m.shortcuts))
		for i, sc := range m.shortcuts {
			if idx := shortcutStart + i; idx < len(m.menu.root) {
				m.shortcutLinks[m.menu.root[idx]] = sc.Link
			}
		}
	}
	m.publish()
	m.layoutChanged()
}

func (m *launcherMenu) layoutChanged() {
	params := []uintptr{gVariantNewUint32(m.menu.revision), gVariantNewInt32(0)}
	var err uintptr
	gDBusConnectionEmitSignal(m.bus, nil, cstr(m.path), cstr(trayMenuInterface), cstr("LayoutUpdated"), gVariantNewTuple(&params[0], 2), &err)
	if err != 0 {
		gErrorFree(err)
	}
}

func (m *launcherMenu) publish() {
	params := []uintptr{gVariantNewString(cstr(launcherEntryURI(m.appID))), menuDict([]uintptr{
		menuDictEntry("quicklist", gVariantNewString(cstr(m.path))),
	})}
	var err uintptr
	gDBusConnectionEmitSignal(m.bus, nil, cstr(launcherEntryPath(m.appID)), cstr("com.canonical.Unity.LauncherEntry"),
		cstr("Update"), gVariantNewTuple(&params[0], 2), &err)
	if err != 0 {
		gErrorFree(err)
	}
}

func launcherChanged(conn, sender, path, iface, signal, params, data uintptr) {
	if root := windowOf(data); root != nil && !root.closing.Load() && root.dockMenu != nil && variantString(params, 2) != "" {
		root.dockMenu.publish()
	}
}

func (w *window) closeDockMenu() {
	if w.primary {
		w.stopAppShortcuts()
	}
	root := w.launcherRoot()
	m := root.dockMenu
	if m == nil {
		return
	}
	if root != w {
		if m.owner == w {
			m.owner = nil
			m.dockEntries = nil
			m.rebuild()
		}
		return
	}
	// libunity advertises an empty string when there is no quicklist.
	m.path = ""
	m.publish()
	gDBusConnectionSignalUnsubscribe(m.bus, m.watch)
	gDBusConnectionUnregisterObject(m.bus, m.registration)
	root.dockMenu = nil
}

func launcherMenuProperty(conn, sender, path, iface, property uintptr, err, data uintptr) uintptr {
	return menuProperty(goString(property))
}

func launcherMenuMethod(conn, sender, path, iface, method, params, invocation, data uintptr) {
	root := windowOf(data)
	if root == nil || root.closing.Load() || root.dockMenu == nil {
		trayError(invocation, "org.freedesktop.DBus.Error.UnknownObject", "no such launcher menu")
		return
	}
	m := root.dockMenu
	if m.menu.readMethod(goString(method), params, invocation) {
		return
	}
	if m.menu.eventMethod(goString(method), params, invocation, func(id int32, name string) {
		if name == "clicked" {
			m.choose(root, id)
		}
	}) {
		return
	}
	switch goString(method) {
	case "AboutToShow":
		if _, _, ok := m.menu.node(variantInt32(params, 0)); !ok {
			trayError(invocation, "org.freedesktop.DBus.Error.InvalidArgs", "no such menu item")
			return
		}
		v := gVariantNewBoolean(0)
		gDBusMethodInvocationReturnValue(invocation, gVariantNewTuple(&v, 1))
	case "AboutToShowGroup":
		var errors []uintptr
		for _, id := range variantInt32s(params, 0) {
			if _, _, ok := m.menu.node(id); !ok {
				errors = append(errors, gVariantNewInt32(id))
			}
		}
		values := []uintptr{menuArray("i", nil), menuArray("i", errors)}
		gDBusMethodInvocationReturnValue(invocation, gVariantNewTuple(&values[0], 2))
	default:
		returnTray(invocation)
	}
}

func (m *launcherMenu) choose(root *window, id int32) bool {
	entry, children, ok := m.menu.node(id)
	if !ok || entry == nil || entry.Disabled || entry.Separator || len(children) != 0 {
		return false
	}
	if link, isShortcut := m.shortcutLinks[id]; isShortcut && link != "" {
		if root == nil || root.closing.Load() || root.engine == nil {
			return false
		}
		if gtkWidgetGetVisible(root.win) != 0 {
			root.windowCommand(&driver.WindowCommand{Action: driver.WindowOrderFront})
		}
		root.engine.Dispatch(driver.Event{Kind: driver.EventOpenLinks, Data: []string{link}})
		return true
	}
	if entry.ID == 0 || m.owner == nil || m.owner.closing.Load() {
		return false
	}
	m.owner.engine.Dispatch(driver.Event{Kind: driver.EventDockMenu, Count: entry.ID})
	return true
}
