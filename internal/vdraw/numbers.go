package vdraw

// numbers.go formats coordinates for the vector output. Two decimals in
// output units (points for PDF, user units for SVG) are far below any
// perceptible or printable threshold, and trimming trailing zeros keeps
// the files compact.

import (
	"strconv"
	"strings"
)

func formatFloat(v float64) string {
	s := strconv.FormatFloat(v, 'f', 2, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(s, "0")
		s = strings.TrimSuffix(s, ".")
	}
	if s == "-0" {
		s = "0"
	}
	return s
}
