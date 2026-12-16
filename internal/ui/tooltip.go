package ui

// Hover tooltip for the map views: the text formatting, wrapping and
// raster drawing of the small non-interactive box shown under the pointer
// while it hovers a feature. It mirrors the details-panel header — feature
// name, one-based inclusive coordinates and strand direction — so both
// places speak the same coordinate language. When several site features
// share the pick point (spec §6) an optional overlap hint
// (siteOverlapHint) is appended as the last line. The tooltip never
// participates in input: it is a plain canvas.Raster held by MapWidget,
// so clicks, drags and scroll keep reaching the map underneath.

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"

	"fyne.io/fyne/v2"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/mapgeom"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/maprender"
)

// Tooltip metrics in logical pixels. tipMargin keeps the box away from the
// widget edge, tipDX/tipDY offset it from the pointer.
const (
	tipPadX    = 6.0
	tipPadY    = 4.0
	tipLineGap = 2.0
	tipDX      = 14.0
	tipDY      = 16.0
	tipMargin  = 2.0
)

// The software painter of the test driver corrupts source pixels whose
// alpha is below 255, so the tooltip box is fully opaque: the map surface
// is opaque too, and the box still reads clearly over it.
var (
	tipBg   = color.RGBA{R: 252, G: 252, B: 252, A: 255}
	tipEdge = color.RGBA{R: 120, G: 120, B: 120, A: 255}
	tipText = color.RGBA{R: 40, G: 40, B: 40, A: 255}
)

// featureTooltipLines builds the tooltip content of a feature as three
// display lines — name, one-based inclusive coordinates (every part of a
// compound feature, in interval order) and strand direction — the same
// information the details-panel header shows. The name and the
// coordinates are record data; the direction label comes from the locale
// l. Keeping the direction on its own line lets the box truncation drop
// coordinate fragments while the name and the strand stay accessible.
func featureTooltipLines(l Language, f dnadata.Feature) []string {
	parts := make([]string, 0, len(f.Intervals))
	for _, iv := range f.Intervals {
		parts = append(parts, fmt.Sprintf("%d–%d", iv.Start+1, iv.End))
	}
	return []string{f.Name, strings.Join(parts, ", "), directionName(l, f.Direction)}
}

// siteOverlapHint builds the optional fourth tooltip line shown when
// several site features share one pick point (spec §6): it names the
// multiplicity and the repeated-click cycling, so the overlap is
// discoverable instead of ambiguous. n is always at least 2; the count
// unit is the plural form of the language l (overlapUnit).
func siteOverlapHint(l Language, n int) string {
	return fmt.Sprintf(l.Text(TextSiteOverlap), n, overlapUnit(l, n))
}

// overlapUnit returns the count unit of the site-overlap hint in the
// language l: English has the singular next to one plural form, Russian
// three (one, few, many — russianPlural).
func overlapUnit(l Language, n int) string {
	if l == LanguageEnglish {
		if n == 1 {
			return "feature"
		}
		return "features"
	}
	return russianPlural(n, "участок", "участка", "участков")
}

// russianPlural picks the Russian plural form of a count: one (1, 21, …),
// few (2–4, 22–24, …) or many (5+, 11–14, …).
func russianPlural(n int, one, few, many string) string {
	switch {
	case n%10 == 1 && n%100 != 11:
		return one
	case n%10 >= 2 && n%10 <= 4 && (n%100 < 12 || n%100 > 14):
		return few
	}
	return many
}

// tooltipSize returns the logical box size that fits the given display
// lines with the padding and the label-face line height.
func tooltipSize(meas mapgeom.TextMeasurer, lines []string) fyne.Size {
	if len(lines) == 0 {
		return fyne.NewSize(0, 0)
	}
	_, lineH := meas.Measure("")
	maxW := 0.0
	for _, l := range lines {
		if w, _ := meas.Measure(l); w > maxW {
			maxW = w
		}
	}
	w := math.Ceil(maxW) + 2*tipPadX
	h := math.Ceil(2*tipPadY + float64(len(lines))*lineH + float64(len(lines)-1)*tipLineGap)
	return fyne.NewSize(float32(w), float32(h))
}

// fitTooltipLines wraps the content lines to maxW and caps them to the
// lines that fit maxH. The first three lines are the name, the coordinates
// and the direction (the order featureTooltipLines produces); an optional
// fourth line is the site-overlap hint (siteOverlapHint). The name comes
// first and the direction last, so an exceptionally long name or a long
// compound interval list drops coordinate fragments (marked by an ellipsis
// line) instead of pushing the box below the viewport, while the name and
// the strand stay readable; the hint is the first line the box drops.
func fitTooltipLines(meas mapgeom.TextMeasurer, lines []string, maxW, maxH float64) []string {
	if len(lines) == 0 || maxW < 1 || maxH <= 0 {
		return nil
	}
	name := wrapTooltipLine(meas, lines[0], maxW)
	coords := wrapTooltipLine(meas, lines[1], maxW)
	dir := wrapTooltipLine(meas, lines[2], maxW)
	var hint []string
	if len(lines) > 3 {
		hint = wrapTooltipLine(meas, lines[3], maxW)
	}
	_, lineH := meas.Measure("")
	avail := int(math.Floor((maxH - 2*tipPadY + tipLineGap) / (lineH + tipLineGap)))
	if avail < 1 {
		return nil
	}
	if len(hint) > 0 && len(name)+len(coords)+len(dir)+len(hint) <= avail {
		return append(append(append(name, coords...), dir...), hint...)
	}
	switch {
	case len(name)+len(coords)+len(dir) <= avail:
		return append(append(name, coords...), dir...)
	case avail == 1:
		return dir[:1]
	case avail == 2:
		return []string{name[0], dir[0]}
	}
	// The name keeps at most avail-2 lines; the coordinates take the room
	// left after one ellipsis line and the direction line.
	dropped := false
	out := name
	if len(out) > avail-2 {
		out = out[:avail-2]
		dropped = true
	}
	room := avail - len(out) - 1 - len(dir)
	if room < 0 {
		room = 0
	}
	if len(coords) > room {
		coords = coords[:room]
		dropped = true
	}
	out = append(out, coords...)
	if dropped && len(out)+1+len(dir) <= avail {
		out = append(out, "…")
	}
	if len(out)+len(dir) > avail {
		dir = dir[:avail-len(out)]
	}
	return append(out, dir...)
}

func wrapTooltipLine(meas mapgeom.TextMeasurer, text string, maxW float64) []string {
	words := strings.Fields(text)
	if len(words) == 0 {
		return []string{""}
	}
	spaceW, _ := meas.Measure(" ")
	var out []string
	cur, curW := "", 0.0
	for _, word := range words {
		ww, _ := meas.Measure(word)
		if ww > maxW {
			if cur != "" {
				out = append(out, cur)
				cur, curW = "", 0
			}
			out = append(out, breakWord(meas, word, maxW)...)
			continue
		}
		switch {
		case cur == "":
			cur, curW = word, ww
		case curW+spaceW+ww > maxW:
			out = append(out, cur)
			cur, curW = word, ww
		default:
			cur, curW = cur+" "+word, curW+spaceW+ww
		}
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

// breakWord splits one oversized token rune by rune into lines no wider
// than maxW; the first rune of a line always starts even if it alone
// exceeds maxW, so the loop can never stall.
func breakWord(meas mapgeom.TextMeasurer, word string, maxW float64) []string {
	var out []string
	cur, curW := "", 0.0
	for _, r := range word {
		rw, _ := meas.Measure(string(r))
		if cur != "" && curW+rw > maxW {
			out = append(out, cur)
			cur, curW = "", 0
		}
		cur += string(r)
		curW += rw
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

// drawTooltip rasterises the tooltip box into img (device pixels, w×h) at
// the given device-pixel scale: near-opaque background, 1px border and the
// display lines in the map label font.
func drawTooltip(img *image.RGBA, w, h int, scale float64, lines []string, faces *maprender.Faces) {
	draw.Draw(img, img.Bounds(), image.NewUniform(tipBg), image.Point{}, draw.Src)
	u := image.NewUniform(tipEdge)
	draw.Draw(img, image.Rect(0, 0, w, 1), u, image.Point{}, draw.Over)
	draw.Draw(img, image.Rect(0, h-1, w, h), u, image.Point{}, draw.Over)
	draw.Draw(img, image.Rect(0, 0, 1, h), u, image.Point{}, draw.Over)
	draw.Draw(img, image.Rect(w-1, 0, w, h), u, image.Point{}, draw.Over)

	face, err := faces.LabelFace(faces.LabelSize() * scale)
	if err != nil {
		return
	}
	// The face was created at device size; convert its ascent back to
	// logical units so the line boxes match the measured layout.
	asc := float64(face.Metrics().Ascent) / 64 / scale
	_, lineH := faces.Measurer().Measure("")
	for i, line := range lines {
		top := tipPadY + float64(i)*(lineH+tipLineGap)
		d := font.Drawer{
			Dst:  img,
			Src:  image.NewUniform(tipText),
			Face: face,
			Dot: fixed.Point26_6{
				X: fixed.Int26_6(tipPadX * scale * 64),
				Y: fixed.Int26_6((top + asc) * scale * 64),
			},
		}
		d.DrawString(line)
	}
}
