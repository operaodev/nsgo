package icumsg

import (
	"strings"
	"testing"
)

func TestParseAndCheckUse(t *testing.T) {
	parts, err := Parse("{count, plural, =0 {none} one {# file for {name}} other {# files for {name}}}")
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	order, uses := Args(parts)
	if len(order) != 2 || order[0] != "count" || order[1] != "name" {
		t.Fatalf("order = %v, want [count name]", order)
	}
	if err := CheckUse("count", "int", uses["count"]); err != nil {
		t.Errorf("CheckUse(count, int) = %v, want nil", err)
	}
	if err := CheckUse("name", "string", uses["name"]); err != nil {
		t.Errorf("CheckUse(name, string) = %v, want nil", err)
	}
	if err := CheckUse("count", "string", uses["count"]); err == nil || !strings.Contains(err.Error(), "cannot count") {
		t.Errorf("CheckUse(count, string) = %v, want cannot count error", err)
	}
	if err := CheckUse("name", "time.Time", UseDate); err != nil {
		t.Errorf("CheckUse(name, time.Time, UseDate) = %v, want nil", err)
	}
	if err := CheckUse("name", "string", UseDate); err == nil {
		t.Errorf("CheckUse(name, string, UseDate) = nil, want error")
	}
	if err := CheckUse("name", "int", UseSelect); err == nil {
		t.Errorf("CheckUse(name, int, UseSelect) = nil, want error")
	}
}

func TestConstantText(t *testing.T) {
	parts, err := Parse("Hello ''world'' '{literal}'")
	if err != nil {
		t.Fatal(err)
	}
	s, ok := ConstantText(parts)
	if !ok || s != "Hello 'world' {literal}" {
		t.Fatalf("ConstantText = (%q, %v), want (%q, true)", s, ok, "Hello 'world' {literal}")
	}
	parts, err = Parse("Hello, {name}!")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := ConstantText(parts); ok {
		t.Fatal("ConstantText returned ok=true for parameterized message")
	}
}

func TestArgsPercentSkeleton(t *testing.T) {
	for _, tc := range []struct {
		msg         string
		wantPercent bool
	}{
		{"{rate, number, percent}", true},
		{"{rate, number, ::percent}", true},
		{"{rate, number, ::percent .0}", true},
		{"{rate, number, ::percent group-off .00}", true},
		{"{rate, number, ::.00}", false},
		{"{rate, number, ::integer}", false},
		{"{rate, number, ::group-off .0#}", false},
		{"{rate, number, ::sign-always .00}", false},
		{"{rate, number, ::sign-except-zero @@@}", false},
		{"{rate, number, ::sign-never @@#}", false},
		{"{rate, number, ::sign-auto @@+}", false},
		{"{rate, number, ::percent sign-always}", true},
	} {
		parts, err := Parse(tc.msg)
		if err != nil {
			t.Fatalf("Parse(%q) failed: %v", tc.msg, err)
		}
		_, uses := Args(parts)
		got := uses["rate"]
		if got&UseNumber == 0 {
			t.Errorf("%q: missing UseNumber in %v", tc.msg, got)
		}
		if (got&UsePercent != 0) != tc.wantPercent {
			t.Errorf("%q: UsePercent = %v, want %v (uses=%v)", tc.msg, got&UsePercent != 0, tc.wantPercent, got)
		}
	}
	for _, bad := range []string{
		"{n, number, ::#@}",
		"{n, number, ::@@+#}",
		"{n, number, ::@@@@@@@@@@@@@@@@@@@@@@}",
		"{n, number, ::@@@@@@@@@@@@@@@@@@@@@@+}",
		"{n, number, ::sign-unknown}",
	} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) succeeded, want error", bad)
		}
	}
	if _, err := Parse("{n, number, ::@@@@@@@@@@@@@@@@@@@@@+}"); err != nil {
		t.Errorf("21-@ plus stem failed: %v", err)
	}
}

func TestParseEdgeCasesAndParity(t *testing.T) {
	if parts, err := Parse(""); err != nil || parts != nil {
		t.Fatalf("Parse(\"\") = (%v, %v), want (nil, nil)", parts, err)
	}
	for _, tc := range []struct {
		src  string
		want string
	}{
		{"Plain ASCII text", "Plain ASCII text"},
		{"Don't stop", "Don't stop"},
		{"Trailing '", "Trailing '"},
		{"Don''t '{quote}' and 'plain'", "Don't {quote} and 'plain'"},
		{"Unclosed '{abc''def", "Unclosed {abc'def"},
		{"# outside plural is literal", "# outside plural is literal"},
	} {
		parts, err := Parse(tc.src)
		if err != nil {
			t.Fatalf("Parse(%q) failed: %v", tc.src, err)
		}
		got, ok := ConstantText(parts)
		if !ok || got != tc.want {
			t.Errorf("Parse(%q) ConstantText = (%q, %v), want (%q, true)", tc.src, got, ok, tc.want)
		}
		order, uses := Args(parts)
		if len(order) != 0 || len(uses) != 0 {
			t.Errorf("Parse(%q) Args = (%v, %v), want empty", tc.src, order, uses)
		}
	}

	// Multiple Text parts joined by ConstantText.
	if s, ok := ConstantText([]Part{Text("a"), Text("b"), Text("c")}); !ok || s != "abc" {
		t.Errorf("ConstantText multi = (%q, %v), want (\"abc\", true)", s, ok)
	}
	if s, ok := ConstantText(nil); !ok || s != "" {
		t.Errorf("ConstantText(nil) = (%q, %v), want (\"\", true)", s, ok)
	}

	// ValidArgName / ValidIdent boundary checks.
	for _, good := range []string{"0", "00", "42", "4294967295", "a", "_a", "name_1", "Z9"} {
		if !ValidArgName(good) {
			t.Errorf("ValidArgName(%q) = false, want true", good)
		}
	}
	for _, bad := range []string{"", "4294967296", "99999999999999999999", "-1", "+1", "1a", "a-b", "a.b", "é"} {
		if ValidArgName(bad) {
			t.Errorf("ValidArgName(%q) = true, want false", bad)
		}
	}

	// Select with >16 cases exercises map fallback + duplicate detection.
	var b strings.Builder
	b.WriteString("{k, select, ")
	for i := range 20 {
		b.WriteString("c")
		b.WriteByte(byte('a' + i))
		b.WriteString(" {val} ")
	}
	b.WriteString("other {def}}")
	parts, err := Parse(b.String())
	if err != nil {
		t.Fatalf("20-case select failed: %v", err)
	}
	if len(parts) != 1 || len(parts[0].(Choice).Cases) != 21 {
		t.Fatalf("20-case select got %d parts", len(parts))
	}
	// Duplicate after >16 cases must still error.
	dup := strings.Replace(b.String(), "other {def}}", "ca {dup} other {def}}", 1)
	if _, err := Parse(dup); err == nil || !strings.Contains(err.Error(), "twice") {
		t.Errorf("duplicate >16 case error = %v, want twice", err)
	}
}
