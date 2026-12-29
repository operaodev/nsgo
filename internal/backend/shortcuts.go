package backend

import (
	"encoding/base64"
	"encoding/json"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// staticShortcuts holds nsgo.yaml's shortcuts encoded as RawURLEncoding base64
// JSON by the nsgo tool (-ldflags -X).
var staticShortcuts string

type encodedShortcut struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	Icon     string `json:"icon,omitempty"`
	Link     string `json:"link"`
}

func configuredShortcuts() []driver.AppShortcut {
	return decodeStaticShortcuts(staticShortcuts)
}

func decodeStaticShortcuts(raw string) []driver.AppShortcut {
	if raw == "" {
		return nil
	}
	data, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return nil
	}
	var items []encodedShortcut
	if err := json.Unmarshal(data, &items); err != nil || len(items) == 0 {
		return nil
	}
	out := make([]driver.AppShortcut, 0, len(items))
	for _, s := range items {
		if s.ID == "" || s.Title == "" || driver.CheckURL(s.Link) != nil {
			continue
		}
		out = append(out, driver.AppShortcut{
			ID:       s.ID,
			Title:    s.Title,
			Subtitle: s.Subtitle,
			Icon:     s.Icon,
			Link:     s.Link,
		})
	}
	return out
}
