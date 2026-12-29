//go:build js && wasm

package harmonyos

import (
	"encoding/json"
	"fmt"
	"syscall/js"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

const (
	japanese    = "HarmonyOS Sans,Noto Sans CJK JP"
	traditional = "HarmonyOS Sans,HarmonyOS Sans TC"
)

func languageFont(language string) driver.TextStyle {
	return driver.TextStyle{Font: driver.Font{Language: language}}
}

// TestMeasureTellsLanguagesApart checks that a text is measured in its language's font, and that the cache answers no language with another's size.
func TestMeasureTellsLanguagesApart(t *testing.T) {
	var families []string
	bridge := js.Global().Get("Object").New()
	measure := js.FuncOf(func(_ js.Value, args []js.Value) any {
		families = append(families, args[4].String())
		return fmt.Sprintf("[%d,20]", 10*len(families))
	})
	defer measure.Release()
	bridge.Set("measure", measure)
	s := &surface{text: &textEngine{bridge: bridge}}
	s.setLocale("zh-Hans")
	sizes := map[driver.Size]string{}
	for range 2 {
		for _, lang := range []string{"zh-Hans", "ja", "zh-Hant", "ko"} {
			size := s.text.measure("直", languageFont(lang), driver.Auto)
			if was, ok := sizes[size]; ok && was != lang {
				t.Errorf("%s is measured as %s", lang, was)
			}
			sizes[size] = lang
		}
	}
	want := []string{"", japanese, traditional, "HarmonyOS Sans,Noto Sans CJK KR"}
	if fmt.Sprint(families) != fmt.Sprint(want) {
		t.Errorf("measured in %q, want %q, each once", families, want)
	}
	s.setLocale("ja-JP")
	s.text.measure("直", languageFont("ja"), driver.Auto)
	if last := families[len(families)-1]; len(families) != 5 || last != "" {
		t.Errorf("after the system turned Japanese, measured in %q, want its own font asked anew", families)
	}
}

func TestTextAndInputsNameTheLanguagesFont(t *testing.T) {
	var sent [][]any
	s := &surface{submitFn: func(ops []byte) {
		var got [][]any
		if err := json.Unmarshal(ops, &got); err != nil {
			t.Fatal(err)
		}
		sent = append(sent, got...)
	}}
	m := newMounter(s)
	s.m = m
	s.setLocale("zh-Hans")
	for id := driver.NodeID(1); id <= 3; id++ {
		m.views[id] = &view{id: id}
	}
	mount := func(id driver.NodeID, c *driver.TextContent) {
		m.views[id].text = c
		m.text(id, c)
	}
	mount(1, &driver.TextContent{Text: "直", Style: languageFont("ja")})
	mount(2, &driver.TextContent{Text: "直骨", Style: languageFont("zh-Hans"), Spans: []driver.TextSpan{{Start: 3, End: 6, Style: languageFont("ja")}}})
	m.input(3, &driver.InputConfig{Style: languageFont("zh-Hant")})
	m.flush()

	check := func(when, text, run, input string, forms bool) {
		t.Helper()
		seen := map[any]int{}
		for _, o := range sent {
			seen[o[0]]++
			switch {
			case o[0] == "t" && o[1] == 1.0:
				if len(o) != 17 || o[6] != text || o[16] != forms {
					t.Errorf("%s: text %v, want family %q and own forms %v", when, o, text, forms)
				}
			case o[0] == "tr":
				var runs []textRun
				if err := json.Unmarshal([]byte(o[2].(string)), &runs); err != nil {
					t.Fatal(err)
				}
				if len(runs) != 2 || runs[1].F != run || runs[1].L != forms || runs[0].L {
					t.Errorf("%s: runs %+v, want the second in %q, own forms %v", when, runs, run, forms)
				}
			case o[0] == "in":
				if o[20] != input || o[26] != false {
					t.Errorf("%s: input %v, want family %q", when, o, input)
				}
			}
		}
		if seen["t"] != 2 || seen["tr"] != 1 || seen["in"] != 1 {
			t.Errorf("%s: sent %v, want both texts, the runs and the input", when, seen)
		}
		sent = nil
	}
	check("mounted", japanese, japanese, traditional, true)

	s.setLocale("zh-Hans-SG")
	if len(sent) != 0 {
		t.Errorf("a locale with the same forms sent %v", sent)
	}
	s.setLocale("ja-JP")
	check("after the system turned Japanese", "", "", traditional, false)
}
