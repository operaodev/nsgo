package harmonyos

import (
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// systemFamily is the family ArkUI sets text in by default.
const systemFamily = "HarmonyOS Sans"

// hanForms names the regional forms of Han characters a language is written in, "" for one written in none.
func hanForms(language string) string {
	// Measuring asks for each text, so this allocates nothing.
	primary, rest := subtag(language)
	switch {
	case strings.EqualFold(primary, "ja"):
		return "ja"
	case strings.EqualFold(primary, "ko"):
		return "ko"
	case !strings.EqualFold(primary, "zh"):
		return ""
	}
	for rest != "" {
		var sub string
		sub, rest = subtag(rest)
		switch {
		case strings.EqualFold(sub, "hans"):
			return "hans"
		case strings.EqualFold(sub, "hant"), strings.EqualFold(sub, "tw"), strings.EqualFold(sub, "hk"), strings.EqualFold(sub, "mo"):
			return "hant"
		}
	}
	return "hans"
}

// subtag cuts the first subtag off a tag, whose separator Android's locales write as '_'.
func subtag(tag string) (first, rest string) {
	if i := strings.IndexAny(tag, "-_"); i >= 0 {
		return tag[:i], tag[i+1:]
	}
	return tag, ""
}

// hanFamilies are the system's families of each regional form.
var hanFamilies = map[string]string{
	"hans": "HarmonyOS Sans SC",
	"hant": "HarmonyOS Sans TC",
	"ja":   "Noto Sans CJK JP",
	"ko":   "Noto Sans CJK KR",
}

// hostFamily returns f's family as ArkUI takes it, in the glyph forms of f.Language on a system in locale. ArkUI's text, inputs, spans and measurer take no locale and shape in the system's (docs/architecture/text.md), so a language with other forms than the system's names their font after the text's own families. A language the system draws already names none, which leaves the text in the font the user chose for the system.
//
// ownForms says the forms are the font's own: the Noto fonts hold every region's and pick by the shaping locale, the system's, unless their locl feature is off.
func hostFamily(f driver.Font, locale string) (family string, ownForms bool) {
	forms := hanForms(f.Language)
	if forms == hanForms(locale) {
		forms = ""
	}
	if f.Family == "" && forms == "" {
		return "", false
	}
	var names []string
	add := func(name string) {
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	for _, fam := range driver.FontFamilies(f.Family) {
		switch fam.Kind {
		case driver.FamilyMonospace:
			add(driver.FontMonospace)
		case driver.FamilySerif:
			add("serif")
		case driver.FamilySystem, driver.FamilyRounded:
			add(systemFamily)
		default:
			add(fam.Name)
		}
	}
	if forms != "" {
		add(systemFamily)
		add(hanFamilies[forms])
		ownForms = forms == "ja" || forms == "ko"
	}
	// ArkUI splits the list at commas and keeps the spaces around them as part of the names.
	return strings.Join(names, ","), ownForms
}
