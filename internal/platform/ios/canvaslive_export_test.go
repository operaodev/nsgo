//go:build ios && nsgotest

package ios

import (
	"github.com/ebitengine/purego/objc"

	"github.com/nsgo-dev/nsgo/internal/platform/apple"
)

// AnnouncementsForTest keeps VoiceOver's announcements from UIKit until restore; heard returns those since it was last called.
func AnnouncementsForTest() (heard func() []string, restore func()) {
	var said []string
	post := uiAccessibilityPost
	onMainSync(func() {
		uiAccessibilityPost = func(notification uint32, argument objc.ID) {
			if notification == announcement {
				said = append(said, apple.GoString(argument))
				return
			}
			post(notification, argument)
		}
	})
	return func() (out []string) {
			onMainSync(func() { out, said = said, nil })
			return out
		}, func() {
			onMainSync(func() { uiAccessibilityPost = post })
		}
}
