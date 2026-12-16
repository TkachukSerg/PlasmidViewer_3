package seqio

import (
	"reflect"
	"testing"
)

func TestNormalizeLocation(t *testing.T) {
	tests := []struct {
		in    string
		want  string
		class locationClass
	}{
		// Plain ranges pass through unchanged.
		{"10..50", "10..50", locationOK},
		{"1..200", "1..200", locationOK},
		// Ranges with partial markers pass through unchanged.
		{"<10..50", "<10..50", locationOK},
		{"10..>50", "10..>50", locationOK},
		{"<10..>50", "<10..>50", locationOK},
		// Lone positions are expanded to the faithful one-base range.
		{"42", "42..42", locationOK},
		{"<42", "<42..42", locationOK},
		{"42>", "42..>42", locationOK},
		{"<42>", "<42..>42", locationOK},
		{"<42..>42", "<42..>42", locationOK},
		{">42", "", locationMalformed},
		{"42<", "", locationMalformed},
		// Spaces are removed (Poly fails on them).
		{"join(10..20, 30..40)", "join(10..20,30..40)", locationOK},
		{" join ( 10..20 ) ", "join(10..20)", locationOK},
		// Nested joins are fine for Poly only when the first comma comes
		// after the first inner parenthesis; otherwise Poly's comma scan
		// (which starts inside the first inner parenthesis) misses it and
		// the parse panics on the trim path.
		{"join(complement(1..5),complement(6..10))", "join(complement(1..5),complement(6..10))", locationOK},
		{"join(complement(1..5),6..10)", "join(complement(1..5),6..10)", locationOK},
		{"join(1..5,join(6..10),11..15)", "", locationUnsupported},
		{"1..5,join(6..10)", "", locationUnsupported},
		{"complement(join(20..30,100..110))", "complement(join(20..30,100..110))", locationOK},
		{"complement(<42)", "complement(<42..42)", locationOK},
		// Operators Poly panics on or cannot represent.
		{"unknown(10..20)", "", locationUnsupported},
		{"order(30..40,50..60)", "", locationUnsupported},
		{"gap(70..80)", "", locationUnsupported},
		// Mixed joins fail the whole file in Poly.
		{"join(10..20,complement(30..40),50..60)", "", locationUnsupported},
		// Malformed input.
		{"", "", locationMalformed},
		{"foo..bar", "", locationMalformed},
		{"1..0", "", locationMalformed},
		{"50..10", "", locationMalformed},
		{"0..5", "", locationMalformed},
		{"1..2..3", "", locationMalformed},
		{"join(1..2", "", locationMalformed},
		{"join(1..2)x", "", locationMalformed},
		{"complement(complement(1..2))", "", locationMalformed},
		{"join()", "", locationMalformed},
	}
	for _, tt := range tests {
		got, class := normalizeLocation(tt.in)
		if class != tt.class {
			t.Errorf("normalizeLocation(%q): class = %v, want %v", tt.in, class, tt.class)
			continue
		}
		if got != tt.want {
			t.Errorf("normalizeLocation(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestSplitLines(t *testing.T) {
	tests := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"a\nb\n", []string{"a", "b"}},
		{"a\nb", []string{"a", "b"}},
		{"a\n\n", []string{"a", ""}},
		{"\n", []string{""}},
		{"a\r\nb\r\n", []string{"a", "b"}},
		{"a\r\n", []string{"a"}},
	}
	for _, tt := range tests {
		got := splitLines(tt.in)
		if !reflect.DeepEqual(got, tt.want) && !(got == nil && tt.want == nil) {
			t.Errorf("splitLines(%q) = %#v, want %#v", tt.in, got, tt.want)
		}
	}
}

func TestParsePosition(t *testing.T) {
	valid := []string{"1", "42", "100000"}
	invalid := []string{"", "0", "-1", "42a", "a42", "1.5", "<42", "42>", "+1"}
	for _, s := range valid {
		if n, ok := parsePosition(s); !ok || n == 0 {
			t.Errorf("parsePosition(%q) = %d, %v; want ok", s, n, ok)
		}
	}
	for _, s := range invalid {
		if _, ok := parsePosition(s); ok {
			t.Errorf("parsePosition(%q) reported ok; want malformed", s)
		}
	}
}

func TestSplitTopLevelCommas(t *testing.T) {
	got, ok := splitTopLevelCommas("1..5,join(6..10),11..15")
	if !ok || len(got) != 3 || got[0] != "1..5" || got[1] != "join(6..10)" || got[2] != "11..15" {
		t.Errorf("splitTopLevelCommas = %#v, %v", got, ok)
	}
	if _, ok := splitTopLevelCommas("join(1..5"); ok {
		t.Error("splitTopLevelCommas accepted unbalanced input")
	}
}
