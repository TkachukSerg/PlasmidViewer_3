package vdraw

// pdf_test.go pins the PDF graphics-state handling of fills: a
// translucent fill must not leak its alpha onto later opaque drawing on
// the same page, on later pages, or after a rotated text — every fill
// resets the fill alpha state, GS0 being the opaque state seeded at
// construction.

import (
	"image/color"
	"strings"
	"testing"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/mapgeom"
)

var (
	testTranslucent = color.RGBA{R: 200, G: 30, B: 30, A: 128}
	testOpaqueBlack = color.RGBA{R: 0, G: 0, B: 0, A: 255}
)

// pageStreams splits a serialized document into its per-page content
// streams, in page order.
func pageStreams(t *testing.T, doc []byte) []string {
	t.Helper()
	rest := string(doc)
	var out []string
	for {
		i := strings.Index(rest, "stream\n")
		if i < 0 {
			return out
		}
		rest = rest[i+len("stream\n"):]
		j := strings.Index(rest, "\nendstream")
		if j < 0 {
			t.Fatalf("document has an unterminated content stream")
		}
		out = append(out, rest[:j])
		rest = rest[j+len("\nendstream"):]
	}
}

func TestPDFOpaqueFillResetsTranslucentAlpha(t *testing.T) {
	p := NewPDF(100, 100)
	p.FillRect(0, 0, 10, 10, testTranslucent)
	p.FillRect(20, 20, 30, 30, testOpaqueBlack)
	p.Text(0, 40, "Я", p.Font(FontLabel, 12), testOpaqueBlack)

	doc := string(p.Bytes())
	// The shared resource dictionary must declare the opaque state GS0
	// and the translucent state used by the first fill.
	if !strings.Contains(doc, "/GS0 << /Type /ExtGState /ca 1 /CA 1 >>") {
		t.Errorf("document lacks the opaque graphics state GS0: %.200q", doc)
	}
	if !strings.Contains(doc, "/ca 0.502") {
		t.Errorf("document lacks the translucent graphics state: %.200q", doc)
	}

	stream := pageStreams(t, []byte(doc))[0]
	first := strings.Index(stream, "re f")
	second := strings.Index(stream[first+1:], "re f")
	if first < 0 || second < 0 {
		t.Fatalf("stream lacks both rectangle fills: %q", stream)
	}
	between := stream[first+1 : first+1+second]
	if !strings.Contains(between, "/GS0 gs") {
		t.Errorf("opaque fill after translucent fill is not preceded by the opaque graphics state: %q", between)
	}
	// Opaque text after the fills must reset alpha too.
	afterText := stream[first+1+second:]
	if !strings.Contains(afterText, "/GS0 gs") {
		t.Errorf("opaque text after translucent fill is not preceded by the opaque graphics state: %q", afterText)
	}
}

func TestPDFAlphaResetAcrossPagesAndRotation(t *testing.T) {
	// A translucent fill on page 1 must not leak onto page 2: the alpha
	// resources are shared, so the opaque reset is available everywhere.
	p := NewPDF(100, 100)
	p.FillRect(0, 0, 10, 10, testTranslucent)
	p.AddPage()
	p.FillRect(0, 0, 10, 10, testOpaqueBlack)
	pages := pageStreams(t, p.Bytes())
	if len(pages) != 2 {
		t.Fatalf("document has %d pages, want 2", len(pages))
	}
	if !strings.Contains(pages[1], "/GS0 gs") {
		t.Errorf("page 2 opaque fill does not reset alpha: %q", pages[1])
	}

	// A rotated translucent text keeps its alpha inside the q/Q pair, and
	// the opaque fill after it must still reset alpha explicitly.
	p2 := NewPDF(100, 100)
	p2.FillRect(0, 0, 10, 10, testTranslucent)
	p2.RotatedText(mapgeom.Point{X: 50, Y: 50}, "Текст", 0.5, p2.Font(FontLabel, 10), testTranslucent)
	p2.FillRect(20, 20, 30, 30, testOpaqueBlack)
	stream := pageStreams(t, p2.Bytes())[0]
	qi := strings.LastIndex(stream, "Q")
	if qi < 0 {
		t.Fatalf("stream lacks the rotation q/Q pair: %q", stream)
	}
	if !strings.Contains(stream[qi:], "/GS0 gs") {
		t.Errorf("opaque fill after RotatedText does not reset alpha: %q", stream[qi:])
	}
}
