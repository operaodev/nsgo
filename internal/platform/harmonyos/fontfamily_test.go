package harmonyos

import (
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func TestHostFamilyNamesTheLanguagesFont(t *testing.T) {
	for _, c := range []struct {
		family, language, locale string
		want                     string
		ownForms                 bool
	}{
		// What the system draws already keeps the font the user chose.
		{"", "", "zh-Hans", "", false},
		{"", "zh-Hans", "zh-Hans", "", false},
		{"", "zh-CN", "zh-Hans-CN", "", false},
		{"", "zh-HK", "zh-Hant-TW", "", false},
		{"", "ja-JP", "ja", "", false},
		{"", "en-US", "zh-Hans", "", false},
		{"monospace", "en", "ja", "monospace", false},
		// ArkUI keeps the space after a comma as part of the name.
		{"", "ja", "zh-Hans", "HarmonyOS Sans,Noto Sans CJK JP", true},
		{"", "ja_JP", "en-US", "HarmonyOS Sans,Noto Sans CJK JP", true},
		{"", "KO-kr", "zh-Hans", "HarmonyOS Sans,Noto Sans CJK KR", true},
		{"", "zh-Hans", "ja-JP", "HarmonyOS Sans,HarmonyOS Sans SC", false},
		{"", "zh", "en", "HarmonyOS Sans,HarmonyOS Sans SC", false},
		{"", "zh-Hant", "zh-Hans", "HarmonyOS Sans,HarmonyOS Sans TC", false},
		{"", "zh_TW", "zh-Hans", "HarmonyOS Sans,HarmonyOS Sans TC", false},
		{"", "zh-Hans-HK", "ja", "HarmonyOS Sans,HarmonyOS Sans SC", false},
		{"monospace", "zh-Hant", "zh-Hans", "monospace,HarmonyOS Sans,HarmonyOS Sans TC", false},
		{`Inter, "Noto Serif", sans-serif`, "ja", "zh-Hans", "Inter,Noto Serif,HarmonyOS Sans,Noto Sans CJK JP", true},
		{`Inter, "Noto Serif", serif`, "", "zh-Hans", "Inter,Noto Serif,serif", false},
	} {
		got, own := hostFamily(driver.Font{Family: c.family, Language: c.language}, c.locale)
		if got != c.want || own != c.ownForms {
			t.Errorf("family %q in %q on a %q system = %q, %v; want %q, %v", c.family, c.language, c.locale, got, own, c.want, c.ownForms)
		}
	}
}

func TestHostFamilyAllocatesNothingForTheSystemsLanguage(t *testing.T) {
	f := driver.Font{Language: "zh-Hans-CN"}
	if n := testing.AllocsPerRun(100, func() { hostFamily(f, "zh-Hans") }); n != 0 {
		t.Errorf("%v allocations, want none", n)
	}
}
