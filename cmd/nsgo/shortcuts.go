package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	projectcfg "github.com/nsgo-dev/nsgo/project"
)

type staticShortcutWire struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	Icon     string `json:"icon,omitempty"`
	Link     string `json:"link"`
}

// encodeStaticShortcuts serializes nsgo.yaml's static shortcuts as URL-safe
// unpadded base64 JSON for -ldflags -X internal/backend.staticShortcuts on
// desktop targets.
func (p *project) encodeStaticShortcuts() string {
	if len(p.Shortcuts) == 0 {
		return ""
	}
	items := make([]staticShortcutWire, len(p.Shortcuts))
	for i, s := range p.Shortcuts {
		items[i] = staticShortcutWire{
			ID:       s.ID,
			Title:    s.Title,
			Subtitle: s.Subtitle,
			Icon:     s.Icon,
			Link:     s.Link,
		}
	}
	raw, err := json.Marshal(items)
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(raw)
}

// desktopActionData is one [Desktop Action <ID>] entry rendered into a Linux
// freedesktop .desktop file from nsgo.yaml's static shortcuts.
type desktopActionData struct {
	ID   string
	Name string
	Icon string
	Link string
}

// linuxDesktopActions converts nsgo.yaml's static shortcuts into freedesktop
// Desktop Action sections, normalizing each action identifier to ASCII letters,
// digits and '-' as required by the Desktop Entry Specification.
func linuxDesktopActions(shortcuts []projectcfg.Shortcut) []desktopActionData {
	if len(shortcuts) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(shortcuts))
	out := make([]desktopActionData, len(shortcuts))
	for i, s := range shortcuts {
		out[i] = desktopActionData{
			ID:   desktopActionID(s.ID, seen),
			Name: s.Title,
			Icon: s.Icon,
			Link: s.Link,
		}
	}
	return out
}

func desktopActionID(raw string, seen map[string]bool) string {
	var b strings.Builder
	b.Grow(len(raw))
	for i := range len(raw) {
		c := raw[i]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' {
			b.WriteByte(c)
		} else {
			b.WriteByte('-')
		}
	}
	base := b.String()
	if base == "" {
		base = "shortcut"
	}
	candidate := base
	for n := 2; seen[candidate]; n++ {
		candidate = fmt.Sprintf("%s-%d", base, n)
	}
	seen[candidate] = true
	return candidate
}

// iosShortcutsPlist returns the UIApplicationShortcutItems Info.plist entry for
// static shortcuts declared in nsgo.yaml on iOS (omitted on tvOS and App Clips).
func (p *project) iosShortcutsPlist(sys *appleOS) string {
	if sys != iOS || p.clipParent != "" || len(p.Shortcuts) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\t<key>UIApplicationShortcutItems</key>\n\t<array>")
	for _, s := range p.Shortcuts {
		b.WriteString("\n\t\t<dict>")
		fmt.Fprintf(&b, "\n\t\t\t<key>UIApplicationShortcutItemType</key><string>%s</string>", xmlText(s.ID))
		fmt.Fprintf(&b, "\n\t\t\t<key>UIApplicationShortcutItemTitle</key><string>%s</string>", xmlText(s.Title))
		if s.Subtitle != "" {
			fmt.Fprintf(&b, "\n\t\t\t<key>UIApplicationShortcutItemSubtitle</key><string>%s</string>", xmlText(s.Subtitle))
		}
		if s.Icon != "" {
			fmt.Fprintf(&b, "\n\t\t\t<key>UIApplicationShortcutItemIconSymbolName</key><string>%s</string>", xmlText(s.Icon))
		}
		fmt.Fprintf(&b, "\n\t\t\t<key>UIApplicationShortcutItemUserInfo</key><dict><key>nsgo.link</key><string>%s</string></dict>", xmlText(s.Link))
		b.WriteString("\n\t\t</dict>")
	}
	b.WriteString("\n\t</array>")
	return b.String()
}
