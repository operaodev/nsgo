//go:build darwin

package apple

import (
	"errors"

	"github.com/ebitengine/purego/objc"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/objcblock"
)

// Find selects a match of find in the page and calls done once with what it found. WebKit's public API tells only whether there is a match; findMarked counts them too where it may. Call it on the main thread.
func (w *Web) Find(find driver.WebFind, done func(driver.WebFindResult, error)) {
	switch {
	case w.web == 0:
		done(driver.WebFindResult{}, errors.New("apple: the web view has no page"))
		return
	case find.Text == "":
		w.endFind()
		done(driver.WebFindResult{}, nil)
		return
	case w.findMarked(find, done):
		return
	}
	w.findPublic(find, done)
}

// findPublic is Find through WebKit's public API, which selects the match without marking the others.
func (w *Web) findPublic(find driver.WebFind, done func(driver.WebFindResult, error)) {
	const method = "findString:withConfiguration:completionHandler:"
	if !responds(w.web, method) {
		done(driver.WebFindResult{}, errors.New(driver.NoWebFind))
		return
	}
	options := objc.ID(Class("WKFindConfiguration")).Send(sel("new"))
	defer options.Send(sel("release"))
	options.Send(sel("setBackwards:"), find.Backward)
	options.Send(sel("setCaseSensitive:"), find.MatchCase)
	options.Send(sel("setWraps:"), true)
	answer := objcblock.New(func(_ objc.Block, result objc.ID) {
		done(driver.WebFindResult{Found: result != 0 && objc.Send[bool](result, sel("matchFound"))}, nil)
	})
	defer answer.Release()
	w.web.Send(sel(method), NSString(find.Text), options, answer)
}
