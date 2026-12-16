package vdraw

// vectorfont_test.go pins the glyph path structure of VectorFont: every
// drawable contour of a glyph must start with its own M command, so
// glyphs with a hole or disconnected contours ('0', '%', 'Ф') produce
// valid SVG/PDF path data instead of bare coordinates after a Z.

import (
	"strings"
	"testing"
)

func TestGlyphPathStartsEveryContourWithM(t *testing.T) {
	f := NewVectorFont(FontLabel, 12)
	if f == nil {
		t.Fatal("NewVectorFont returned nil for the packaged face")
	}
	// '0' has a hole (2 contours), '%' has disconnected contours (5)
	// and 'Ф' has 3: all expose an M placed outside the contour loop.
	for _, r := range []rune{'0', '%', 'Ф'} {
		contours := f.GlyphOutlines(r)
		nonEmpty := 0
		for _, c := range contours {
			if len(c.Segs) > 0 {
				nonEmpty++
			}
		}
		if nonEmpty < 2 {
			t.Fatalf("glyph %q has %d drawable contours, want >= 2 for this test", r, nonEmpty)
		}
		path := f.GlyphPath(r, 3.5, 9.25)
		if !strings.HasPrefix(path, "M") {
			t.Errorf("glyph %q: path %q does not start with M", r, path)
		}
		if got := strings.Count(path, "M"); got != nonEmpty {
			t.Errorf("glyph %q: path has %d M commands, want %d (one per drawable contour)", r, got, nonEmpty)
		}
		// After every Z the path must end or open a new contour with M;
		// bare coordinates after a Z are the invalid shape this guards.
		for i := 0; i < len(path); i++ {
			if path[i] != 'Z' {
				continue
			}
			rest := strings.TrimSpace(path[i+1:])
			if rest != "" && !strings.HasPrefix(rest, "M") {
				t.Errorf("glyph %q: path continues with %q after Z, expected M or end of path",
					r, rest[:min(len(rest), 12)])
			}
		}
	}
}

func TestSVGTextMultiContourGlyphPath(t *testing.T) {
	// End-to-end through the SVG canvas: the text path of a multi-contour
	// glyph must carry one M per drawable contour.
	s := NewSVG(100, 40)
	f := s.Font(FontLabel, 12)
	s.Text(5, 5, "0%", f, testOpaqueBlack)
	doc := string(s.Bytes())
	if got, want := strings.Count(doc, "M"), 2+5; got != want {
		t.Errorf("SVG text path has %d M commands, want %d ('0' has 2 contours, '%%' has 5)", got, want)
	}
}
