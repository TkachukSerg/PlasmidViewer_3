// Package fontres embeds the fonts used by the map and details renderers.
//
// NotoSans-Regular (proportional labels) and DejaVuSansMono-Powerline
// (two-strand details) are redistributed from the font bundle shipped with
// fyne.io/fyne/v2 v2.8.4. Their licenses (SIL OFL 1.1 and the Bitstream
// Vera style license) are kept next to the font files in this directory.
package fontres

import _ "embed"

//go:embed NotoSans-Regular.ttf
var notoSansRegular []byte

//go:embed DejaVuSansMono-Powerline.ttf
var dejavuSansMono []byte

// NotoSansRegular returns the embedded proportional font file.
func NotoSansRegular() []byte { return notoSansRegular }

// DejaVuSansMono returns the embedded monospace font file.
func DejaVuSansMono() []byte { return dejavuSansMono }
