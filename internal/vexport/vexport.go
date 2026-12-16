// Package vexport renders the viewer's export views — the full circular
// map, the full linear map, the current details-panel fragment and the
// localized record-info report — as standalone vector documents (SVG or
// PDF) through the vdraw canvases. Every scene draws the very same
// mapgeom layouts, colors and content the on-screen renderers paint, so an
// export shows exactly what the screen shows: no rasters, no fonts and no
// external resources, only vector paths and glyph outlines.
package vexport

// Format selects the vector document an export writes.
type Format int

const (
	// FormatPDF writes a PDF 1.4 document; long reports flow across pages.
	FormatPDF Format = iota
	// FormatSVG writes one standalone SVG document.
	FormatSVG
)

// Extension returns the file extension of the format, with the leading
// period (the storage filter convention of the file dialogs).
func (f Format) Extension() string {
	if f == FormatSVG {
		return ".svg"
	}
	return ".pdf"
}

// Formats returns the export formats in menu order.
func Formats() []Format { return []Format{FormatPDF, FormatSVG} }
