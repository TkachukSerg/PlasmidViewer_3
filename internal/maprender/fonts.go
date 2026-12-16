// Package maprender rasterises map geometry (internal/mapgeom) into images
// using golang.org/x/image/vector for paths and golang.org/x/image/font for
// text. Rendering works in device pixels: the caller passes a scale factor
// (device pixels per logical pixel, i.e. the HiDPI ratio) and the renderer
// multiplies the logical geometry from mapgeom by it.
package maprender

import (
	"fmt"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/fontres"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/mapgeom"
)

// Faces holds the parsed embedded fonts and the logical sizes used for
// layout. Renderer calls create scaled faces from the same parsed fonts, so
// measurement and drawing always agree on glyph shapes.
type Faces struct {
	label *opentype.Font
	mono  *opentype.Font

	labelSize float64
	monoSize  float64
}

// NewFaces parses the embedded fonts. labelSize is the logical size of map
// labels, monoSize that of the two-strand details view.
func NewFaces(labelSize, monoSize float64) (*Faces, error) {
	label, err := opentype.Parse(fontres.NotoSansRegular())
	if err != nil {
		return nil, fmt.Errorf("parse NotoSans: %w", err)
	}
	mono, err := opentype.Parse(fontres.DejaVuSansMono())
	if err != nil {
		return nil, fmt.Errorf("parse DejaVu Sans Mono: %w", err)
	}
	return &Faces{label: label, mono: mono, labelSize: labelSize, monoSize: monoSize}, nil
}

// LabelSize returns the logical label size used by layout and renderer.
func (f *Faces) LabelSize() float64 { return f.labelSize }

// MonoSize returns the logical monospace size of the details view.
func (f *Faces) MonoSize() float64 { return f.monoSize }

// LabelFace returns a proportional face at the given size in device pixels.
func (f *Faces) LabelFace(size float64) (*opentype.Face, error) {
	return newFace(f.label, size)
}

// MonoFace returns a monospace face at the given size in device pixels.
func (f *Faces) MonoFace(size float64) (*opentype.Face, error) {
	return newFace(f.mono, size)
}

func newFace(f *opentype.Font, size float64) (*opentype.Face, error) {
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72})
	if err != nil {
		return nil, err
	}
	return face.(*opentype.Face), nil
}

// Measurer reports label extents with the logical-size label face, the same
// face the renderer draws with after scaling.
func (f *Faces) Measurer() mapgeom.TextMeasurer {
	face, err := f.LabelFace(f.labelSize)
	if err != nil {
		return noopMeasurer{}
	}
	return faceMeasurer{face}
}

type faceMeasurer struct{ face *opentype.Face }

func (m faceMeasurer) Measure(s string) (float64, float64) {
	met := m.face.Metrics()
	return float64(font.MeasureString(m.face, s)) / 64,
		float64(met.Ascent+met.Descent) / 64
}

type noopMeasurer struct{}

func (noopMeasurer) Measure(string) (float64, float64) { return 40, 12 }
