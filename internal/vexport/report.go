package vexport

// report.go draws the localized record-info report — the «О записи» card
// content as a paginated vector document, without any map. The lines come
// from the record-info card (internal/ui/recinfo.go) in the interface
// language; the scene only wraps, flows and draws them.

import (
	"strings"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/maprender"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/vdraw"
)

// Report page geometry, in logical points: the report flows on fixed
// pages (A4 portrait) instead of one endless sheet like the SVG maps.
const (
	ReportPageWidth  = 595.0
	ReportPageHeight = 842.0
	reportMargin     = 40.0
	// lineGap is the extra leading between two report lines.
	lineGap = 4.0
	// titleGap separates the title from the first body line.
	titleGap = 10.0
)

// ReportLine is one line of the record-info report. Mono marks the
// imported-translation block, drawn with the monospace face like the card.
type ReportLine struct {
	Text string
	Mono bool
}

// Report is the localized record-info report scene.
type Report struct {
	// Title is the localized dialog title drawn as the report heading.
	Title string
	// Lines are the card lines in order; empty-text lines keep their
	// spacing (the card's paragraph breaks).
	Lines []ReportLine
	// FontPx and TitlePx are the logical sizes of the body and heading
	// faces.
	FontPx, TitlePx float64
}

// DrawRecordInfo draws the report into cv. When cv paginates (the PDF
// canvas implements vdraw.PageFlow), lines flow across pages; otherwise
// the caller must have sized the document with ReportHeight.
func DrawRecordInfo(cv vdraw.Canvas, r Report) {
	body := cv.Font(vdraw.FontLabel, r.FontPx)
	mono := cv.Font(vdraw.FontMono, r.FontPx)
	if body == nil {
		return
	}
	pal := maprender.PaletteColors()
	width, height := cv.Size()
	cv.FillRect(0, 0, width, height, pal.Background)

	y := reportMargin
	if title := cv.Font(vdraw.FontLabel, r.TitlePx); title != nil && r.Title != "" {
		cv.Text(reportMargin, y, r.Title, title, pal.Label)
		y += title.Ascent() + title.Descent() + titleGap
	}
	step := body.Ascent() + body.Descent() + lineGap
	monoStep := step
	if mono != nil {
		monoStep = mono.Ascent() + mono.Descent() + lineGap
	}
	textWidth := width - 2*reportMargin
	for _, line := range r.Lines {
		font, lineStep := body, step
		if line.Mono && mono != nil {
			font, lineStep = mono, monoStep
		}
		for _, seg := range wrapLine(font, line.Text, textWidth) {
			if pf, ok := cv.(vdraw.PageFlow); ok && y+lineStep > pf.FlowLimit() { //nolint
				pf.FlowBreak()
				y = reportMargin
			}
			if seg != "" {
				cv.Text(reportMargin, y, seg, font, pal.Label)
			}
			y += lineStep
		}
	}
}

// ReportHeight returns the total document height the report needs when it
// is drawn on a single page (the SVG export); the PDF canvas paginates
// instead and ignores it. fs provides the report faces.
func ReportHeight(r Report, fs vdraw.FontSource) float64 {
	body := fs.Font(vdraw.FontLabel, r.FontPx)
	mono := fs.Font(vdraw.FontMono, r.FontPx)
	if body == nil {
		return ReportPageHeight
	}
	step := body.Ascent() + body.Descent() + lineGap
	monoStep := step
	if mono != nil {
		monoStep = mono.Ascent() + mono.Descent() + lineGap
	}
	textWidth := ReportPageWidth - 2*reportMargin
	h := reportMargin
	if r.Title != "" {
		if title := fs.Font(vdraw.FontLabel, r.TitlePx); title != nil {
			h += title.Ascent() + title.Descent() + titleGap
		}
	}
	for _, line := range r.Lines {
		font, lineStep := body, step
		if line.Mono && mono != nil {
			font, lineStep = mono, monoStep
		}
		n := len(wrapLine(font, line.Text, textWidth))
		if n == 0 {
			n = 1
		}
		h += float64(n) * lineStep
	}
	return h + reportMargin
}

// wrapLine breaks s into rendered lines no wider than width: greedy word
// wrap, with words longer than the line broken at the character level.
func wrapLine(f vdraw.Font, s string, width float64) []string {
	if s == "" {
		return []string{""}
	}
	words := strings.Fields(s)
	if len(words) == 0 {
		return []string{""}
	}
	var out []string
	cur := ""
	flush := func() {
		out = append(out, cur)
		cur = ""
	}
	for _, w := range words {
		for f.Width(w) > width {
			// A word wider than the line: break it at the character
			// level so no glyph falls off the page.
			run := ""
			for _, r := range w {
				if f.Width(run+string(r)) > width && run != "" {
					out = append(out, run)
					run = string(r)
				} else {
					run += string(r)
				}
			}
			w = run
			if cur != "" {
				flush()
			}
		}
		switch {
		case cur == "":
			cur = w
		case f.Width(cur+" "+w) <= width:
			cur += " " + w
		default:
			flush()
			cur = w
		}
	}
	if cur != "" {
		flush()
	}
	if len(out) == 0 {
		out = []string{""}
	}
	return out
}

// r_width returns the canvas width (the report always spans the full
// document width).
func r_width(cv vdraw.Canvas) float64 {
	w, _ := cv.Size()
	return w
}

// heightOf returns the canvas height for the background fill.
func heightOf(cv vdraw.Canvas, r Report) float64 {
	_, h := cv.Size()
	if pf, ok := cv.(vdraw.PageFlow); ok {
		return pf.FlowLimit()
	}
	return h
}
