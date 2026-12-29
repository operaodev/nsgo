package icumsg

import "testing"

var benchPlainMessages = []string{
	"Save",
	"Cancel",
	"Settings",
	"Loading your workspace...",
	"No items found in this folder.",
}

var benchQuotedMessages = []string{
	"Don''t delete '{item}'",
	"Hello ''world'' '{literal}' and more text here",
	"It''s ready: '{a}' / '{b}'",
}

var benchSimpleArgMessages = []string{
	"Hello, {name}!",
	"Welcome back, {user}. You have {count, number} unread notifications.",
	"Progress: {rate, number, ::percent group-off .00} as of {when, date, ::yMMMd}",
	"Total: {amount, number, ::.00 sign-always} ({updated, time, short})",
}

var benchComplexMessages = []string{
	"{count, plural, =0 {No files} one {# file for {name}} other {# files for {name}}}",
	"{count, plural, offset:1 =0 {Nobody liked this} =1 {{name} liked this} one {{name} and # other liked this} other {{name} and # others liked this}}",
	"{gender, select, female {{name} updated her {count, plural, one {# item} other {# items}}} male {{name} updated his {count, plural, one {# item} other {# items}}} other {{name} updated their {count, plural, one {# item} other {# items}}}}",
	"{pos, selectordinal, one {#st place} two {#nd place} few {#rd place} other {#th place}}",
}

func BenchmarkParsePlainText(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		for _, s := range benchPlainMessages {
			if _, err := Parse(s); err != nil {
				b.Fatal(err)
			}
		}
	}
}

func BenchmarkParseQuotedText(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		for _, s := range benchQuotedMessages {
			if _, err := Parse(s); err != nil {
				b.Fatal(err)
			}
		}
	}
}

func BenchmarkParseSimpleArgs(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		for _, s := range benchSimpleArgMessages {
			if _, err := Parse(s); err != nil {
				b.Fatal(err)
			}
		}
	}
}

func BenchmarkParseComplexPluralSelect(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		for _, s := range benchComplexMessages {
			if _, err := Parse(s); err != nil {
				b.Fatal(err)
			}
		}
	}
}

func BenchmarkInspectPipeline(b *testing.B) {
	var parsed [][]Part
	for _, list := range [][]string{benchPlainMessages, benchSimpleArgMessages, benchComplexMessages} {
		for _, s := range list {
			p, err := Parse(s)
			if err != nil {
				b.Fatal(err)
			}
			parsed = append(parsed, p)
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		for _, p := range parsed {
			_, _ = ConstantText(p)
			order, uses := Args(p)
			for _, name := range order {
				_ = uses[name]
			}
			_ = PluralCases(p, "plural")
		}
	}
}
