package ui

// Display colours of the annotation layers (Settings → «Слои»): every
// annotation group gets exactly one opaque colour, used uniformly for all
// its features on the ring, the linear overview and the details panel —
// including the marks of the imported site layer. The colours are
// presentation state of the current record only: they are never written
// back into dnadata.Record or dnadata.Feature.Color, never persisted to
// disk, and a record replacement resets them to the deterministic defaults
// exactly like the layer visibility does.
//
// The defaults prefer the group's own imported feature colour — the first
// opaque feature colour of the group in record order — and resolve
// collisions deterministically: a group whose preferred colour is already
// taken falls back to a golden-angle hue sequence, so the assignment is
// unique per group and never depends on Go map iteration order (the group
// order itself is the stable AnnGroups order).

import (
	"fmt"
	"image/color"
	"math"
)

// layerPresetColors is the fixed preset palette offered by the layer
// colour popup, in display order. The entries are opaque and distinct by
// RGB; the popup additionally offers the group's current colour when it
// is not one of the presets, so a colour can always be re-picked.
var layerPresetColors = []color.RGBA{
	{R: 198, G: 40, B: 40, A: 255},  // red
	{R: 239, G: 108, B: 0, A: 255},  // orange
	{R: 251, G: 192, B: 45, A: 255}, // amber
	{R: 46, G: 125, B: 50, A: 255},  // green
	{R: 0, G: 121, B: 107, A: 255},  // teal
	{R: 0, G: 172, B: 193, A: 255},  // cyan
	{R: 2, G: 136, B: 209, A: 255},  // blue
	{R: 40, G: 53, B: 147, A: 255},  // indigo
	{R: 118, G: 55, B: 166, A: 255}, // violet
	{R: 197, G: 71, B: 150, A: 255}, // magenta
	{R: 121, G: 85, B: 72, A: 255},  // brown
	{R: 97, G: 97, B: 97, A: 255},   // grey
}

// LayerPresetColors returns the popup preset palette in grid order. It is
// a copy: callers (the smoke check, tests) may not mutate the palette.
func LayerPresetColors() []color.RGBA {
	out := make([]color.RGBA, len(layerPresetColors))
	copy(out, layerPresetColors)
	return out
}

// layerColorKey is the RGB triple of a display colour; uniqueness of the
// defaults is judged by it, so alpha never participates.
type layerColorKey struct{ r, g, b uint8 }

func layerColorKeyOf(c color.RGBA) layerColorKey {
	return layerColorKey{c.R, c.G, c.B}
}

// opaqueLayerColor reports whether c is a fully opaque display colour.
// Colours with any other alpha are not usable as a group default: the
// layer colours are opaque by contract.
func opaqueLayerColor(c color.RGBA) (color.RGBA, bool) {
	if c.A != 255 {
		return color.RGBA{}, false
	}
	return c, true
}

// generatedLayerColor returns the k-th colour of the deterministic
// fallback sequence: the hue advances by the golden-angle conjugate each
// step at fixed saturation and value, so consecutive entries are always
// far apart in hue and the sequence covers the wheel before repeating.
func generatedLayerColor(k int) color.RGBA {
	hue := math.Mod(float64(k)*137.50776405003785, 360)
	return hsvLayerColor(hue, 0.72, 0.86)
}

// hsvLayerColor converts hue (degrees), saturation and value in [0, 1] to
// an opaque RGB colour.
func hsvLayerColor(h, s, v float64) color.RGBA {
	h = math.Mod(h, 360) / 60
	i := int(math.Floor(h))
	f := h - math.Floor(h)
	p := v * (1 - s)
	q := v * (1 - f*s)
	t := v * (1 - (1-f)*s)
	var r, g, b float64
	switch i % 6 {
	case 0:
		r, g, b = v, t, p
	case 1:
		r, g, b = q, v, p
	case 2:
		r, g, b = p, v, t
	case 3:
		r, g, b = p, q, v
	case 4:
		r, g, b = t, p, v
	case 5:
		r, g, b = v, p, q
	}
	return color.RGBA{
		R: uint8(r*255 + 0.5), G: uint8(g*255 + 0.5), B: uint8(b*255 + 0.5),
		A: 255,
	}
}

// assignLayerColors computes the default display colour of every annotation
// group. The groups arrive in the stable AnnGroups order and preferred
// carries each group's first opaque imported feature colour (record order);
// a group keeps its preferred colour unless that colour is already taken
// by an earlier group, in which case the deterministic generated sequence
// supplies the next unused colour. The result is a bijection group →
// opaque colour that depends only on the group order and the imported
// colours, never on map iteration order.
func assignLayerColors(groups []AnnGroup, preferred map[string]color.RGBA) map[string]color.RGBA {
	out := make(map[string]color.RGBA, len(groups))
	used := make(map[layerColorKey]bool, len(groups))
	for _, g := range groups {
		col, ok := opaqueLayerColor(preferred[g.Key])
		if !ok || used[layerColorKeyOf(col)] {
			for k := 0; ; k++ {
				col = generatedLayerColor(k)
				if !used[layerColorKeyOf(col)] {
					break
				}
			}
		}
		used[layerColorKeyOf(col)] = true
		out[g.Key] = col
	}
	return out
}

// formatLayerColor renders a display colour for the popup label and the
// swatch accessibility label, e.g. «#C62828».
func formatLayerColor(c color.RGBA) string {
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}
