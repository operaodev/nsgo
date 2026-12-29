package chat

import (
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/base/textview"
)

func referencePlainDocument(text string) textview.Document {
	var content []textview.Inline
	for i, line := range strings.Split(text, "\n") {
		if i > 0 {
			content = append(content, textview.Break{})
		}
		if line != "" {
			content = append(content, textview.Text{Text: line})
		}
	}
	return textview.Document{Blocks: []textview.Block{textview.Paragraph{Content: content}}}
}

func TestPlainDocumentParity(t *testing.T) {
	cases := []string{
		"",
		"hello",
		"\n",
		"\n\n\n",
		"hello\n",
		"\nhello",
		"a\nb\nc",
		"line 1\n\nline 3\n\n\nline 6\n",
	}
	for _, tc := range cases {
		got := plainDocument(tc)
		want := referencePlainDocument(tc)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("plainDocument(%q)\ngot:  %#v\nwant: %#v", tc, got, want)
		}
	}
}

func referenceDraftEqual(d, other Draft) bool {
	a, b := d.Normalized().Runs, other.Normalized().Runs
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if (a[i].Token == nil) != (b[i].Token == nil) {
			return false
		}
		if a[i].Token != nil {
			if *a[i].Token != *b[i].Token {
				return false
			}
		} else if a[i].Text != b[i].Text {
			return false
		}
	}
	return true
}

func TestDraftEqualParityAndZeroAlloc(t *testing.T) {
	tokA := Token{ID: "1", Label: "a.go", Kind: "file"}
	tokB := Token{ID: "2", Label: "b.go", Kind: "file"}
	drafts := []Draft{
		{},
		{Runs: []Run{TextRun("")}},
		{Runs: []Run{TextRun(""), TextRun("")}},
		{Runs: []Run{TextRun("hello world")}},
		{Runs: []Run{TextRun("hel"), TextRun(""), TextRun("lo "), TextRun("world")}},
		{Runs: []Run{TextRun("hello"), TextRun(" world!")}},
		{Runs: []Run{TokenRun(tokA)}},
		{Runs: []Run{TextRun(""), TokenRun(tokA), TextRun("")}},
		{Runs: []Run{TokenRun(tokB)}},
		{Runs: []Run{TextRun("open "), TokenRun(tokA), TextRun(" and "), TokenRun(tokB)}},
		{Runs: []Run{TextRun("op"), TextRun("en "), TokenRun(tokA), TextRun(""), TextRun(" a"), TextRun("nd "), TokenRun(tokB), TextRun("")}},
		{Runs: []Run{TextRun("open "), TokenRun(tokA), TextRun(" and"), TokenRun(tokB)}},
	}
	for i, a := range drafts {
		for j, b := range drafts {
			got := a.Equal(b)
			want := referenceDraftEqual(a, b)
			if got != want {
				t.Fatalf("draft[%d].Equal(draft[%d]) = %v, want %v", i, j, got, want)
			}
		}
	}

	a := drafts[9]
	b := drafts[10]
	allocs := testing.AllocsPerRun(100, func() {
		if !a.Equal(b) {
			t.Fatal("expected equal")
		}
	})
	if allocs != 0 {
		t.Fatalf("Draft.Equal allocs = %v, want 0", allocs)
	}
}
