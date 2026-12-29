package android

import (
	"cmp"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// filterWebHosts returns b without the loads its web views' hosts refuse (driver.WebConfig.RefusedSource), each reported as a refused navigation: a config's source becomes about:blank, and a WebLoad is dropped, leaving the page shown, as is one for a view whose config never came. webs holds the configs of the surface's web views, which it keeps. Every source, base URL and HTML goes to Java through here, so the parser core asks, stricter than android.net.Uri, decides; WebNode checks the loads it starts itself, such as a reload.
func filterWebHosts(webs map[driver.NodeID]*driver.WebConfig, b *driver.MountBatch, dispatch func(driver.Event)) *driver.MountBatch {
	refuse := func(id driver.NodeID, url string) {
		dispatch(driver.Event{Kind: driver.EventError, ID: id, Text: driver.RefusedNavigation(url),
			Navigation: &driver.WebNavigation{URL: url}})
	}
	// held are the items left once one changed: a test's observer may hold the batch, which stays as it is.
	var held []driver.MountItem
	copied := false
	for i, it := range b.Items {
		keep, changed := true, false
		switch it.Kind {
		case driver.ItemDelete:
			delete(webs, it.ID)
		case driver.ItemWeb:
			c := it.Web()
			if c == nil {
				break
			}
			old := webs[it.ID]
			webs[it.ID] = c
			if url := c.RefusedSource(c.Source); url != "" {
				blank := *c
				blank.Source = driver.WebSource{Src: "about:blank"}
				it.Payload, changed = &blank, true
				// A config sent again for another field reports its source once.
				if old == nil || old.Source != c.Source || old.RefusedSource(old.Source) == "" {
					refuse(it.ID, url)
				}
			}
		case driver.ItemWebCommand:
			src, _ := it.Data().(*driver.WebSource)
			if it.WebCommand != driver.WebLoad || src == nil {
				break
			}
			if c := webs[it.ID]; c == nil {
				keep = false
				refuse(it.ID, cmp.Or(src.Src, src.BaseURL))
			} else if url := c.RefusedSource(*src); url != "" {
				keep = false
				refuse(it.ID, url)
			}
		}
		if (changed || !keep) && !copied {
			held, copied = append(make([]driver.MountItem, 0, len(b.Items)), b.Items[:i]...), true
		}
		if copied && keep {
			held = append(held, it)
		}
	}
	if !copied {
		return b
	}
	out := *b
	out.Items = held
	return &out
}
