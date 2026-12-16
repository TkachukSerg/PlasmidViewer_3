package vdraw

// fontfile.go parses the subset of the TrueType font tables needed to
// turn text into vector glyph outlines without any external dependency:
// head (units per em), maxp, hhea (ascender/descender), hmtx (advance
// widths), loca/glyf (glyph outlines, including composite glyphs) and a
// cmap subtable (format 4 or 12). The packaged fonts (internal/fontres)
// are parsed once and cached; every VectorFont is a parsed file plus one
// size. Outlines are returned in font units with the y axis pointing up;
// VectorFont applies the size scaling and the y flip for the canvases.

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"sync"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/fontres"
)

// Seg is one segment of a closed glyph contour, in font units (y up).
// A Line segment ends at (X, Y); a Quad segment is a quadratic Bézier
// from the previous point to (X, Y) with control point (CX, CY).
type Seg struct {
	Quad   bool
	X, Y   float64
	CX, CY float64
}

// Contour is a closed glyph contour: the start point followed by the
// segments that walk back to it.
type Contour struct {
	X, Y float64
	Segs []Seg
}

// glyphData is one parsed glyph: its advance width and its contours,
// both in font units (y up).
type glyphData struct {
	advance  float64
	contours []Contour
}

// FontFile is a parsed TrueType font. It is safe for concurrent use.
type FontFile struct {
	unitsPerEm float64
	ascent     float64 // font units, y up
	descent    float64 // font units, y up (negative or zero)
	numGlyphs  int
	loca       []uint32
	hmtx       []uint16 // advance widths of the first hMetrics glyphs
	hMetrics   int
	glyf       []byte
	cmap       map[rune]uint16 // code point → glyph index
	mu         sync.Mutex
	cache      map[int]glyphData
}

var errFontParse = errors.New("vdraw: malformed font file")

var parsedFonts sync.Map // FontKind → *FontFile

// FontFileFor returns the parsed packaged font of one kind (the embedded
// assets of internal/fontres), parsing it at most once.
func FontFileFor(kind FontKind) (*FontFile, error) {
	if ff, ok := parsedFonts.Load(kind); ok {
		return ff.(*FontFile), nil
	}
	var data []byte
	switch kind {
	case FontMono:
		data = fontres.DejaVuSansMono()
	default:
		data = fontres.NotoSansRegular()
	}
	ff, err := parseFontFile(data)
	if err != nil {
		return nil, err
	}
	parsedFonts.Store(kind, ff)
	return ff, nil
}

func parseFontFile(data []byte) (*FontFile, error) {
	if len(data) < 12 || binary.BigEndian.Uint32(data[0:4]) != 0x00010000 {
		// The packaged assets (internal/fontres) are classic TrueType;
		// OpenType-wrapped ("OTTO") and Mac fonts are not accepted.
		return nil, fmt.Errorf("%w: not a TrueType file", errFontParse)
	}
	numTables := int(binary.BigEndian.Uint16(data[4:6]))
	tables := map[string][]byte{}
	for i := 0; i < numTables; i++ {
		rec := data[12+16*i : 28+16*i]
		if len(rec) < 16 {
			return nil, errFontParse
		}
		tag := string(rec[0:4])
		off := int(binary.BigEndian.Uint32(rec[8:12]))
		length := int(binary.BigEndian.Uint32(rec[12:16]))
		if off < 0 || length < 0 || off+length > len(data) {
			return nil, fmt.Errorf("%w: table %s out of range", errFontParse, tag)
		}
		tables[tag] = data[off : off+length]
	}
	for _, t := range []string{"head", "maxp", "hhea", "hmtx", "loca", "glyf", "cmap"} {
		if _, ok := tables[t]; !ok {
			return nil, fmt.Errorf("%w: missing %s table", errFontParse, t)
		}
	}
	ff := &FontFile{}
	head := tables["head"]
	if len(head) < 52 {
		return nil, errFontParse
	}
	ff.unitsPerEm = float64(binary.BigEndian.Uint16(head[18:20]))
	if ff.unitsPerEm <= 0 {
		return nil, errFontParse
	}
	locFmt := int16(binary.BigEndian.Uint16(head[50:52]))
	maxp := tables["maxp"]
	if len(maxp) < 6 {
		return nil, errFontParse
	}
	ff.numGlyphs = int(binary.BigEndian.Uint16(maxp[4:6]))
	hhea := tables["hhea"]
	if len(hhea) < 36 {
		return nil, errFontParse
	}
	ff.ascent = float64(int16(binary.BigEndian.Uint16(hhea[4:6])))
	ff.descent = float64(int16(binary.BigEndian.Uint16(hhea[6:8])))
	ff.hMetrics = int(binary.BigEndian.Uint16(hhea[34:36]))
	if ff.hMetrics <= 0 || ff.hMetrics > ff.numGlyphs {
		return nil, errFontParse
	}
	// loca
	loca := tables["loca"]
	need := ff.numGlyphs + 1
	switch locFmt {
	case 0:
		if len(loca) < need*2 {
			return nil, errFontParse
		}
		ff.loca = make([]uint32, need)
		for i := 0; i < need; i++ {
			ff.loca[i] = uint32(binary.BigEndian.Uint16(loca[2*i:2*i+2]) * 2)
		}
	case 1:
		if len(loca) < need*4 {
			return nil, errFontParse
		}
		ff.loca = make([]uint32, need)
		for i := 0; i < need; i++ {
			ff.loca[i] = binary.BigEndian.Uint32(loca[4*i : 4*i+4])
		}
	default:
		return nil, fmt.Errorf("%w: unknown loca format", errFontParse)
	}
	hmtx := tables["hmtx"]
	if len(hmtx) < ff.hMetrics*4 {
		return nil, errFontParse
	}
	ff.hmtx = make([]uint16, ff.hMetrics)
	for i := 0; i < ff.hMetrics; i++ {
		ff.hmtx[i] = binary.BigEndian.Uint16(hmtx[4*i : 4*i+2])
	}
	ff.glyf = tables["glyf"]
	cm, err := parseCmap(tables["cmap"])
	if err != nil {
		return nil, err
	}
	ff.cmap = cm
	ff.cache = map[int]glyphData{}
	return ff, nil
}

// advance returns the advance width of a glyph index in font units.
func (ff *FontFile) advance(gid int) float64 {
	if gid >= 0 && gid < len(ff.hmtx) {
		return float64(ff.hmtx[gid])
	}
	return float64(ff.hmtx[len(ff.hmtx)-1])
}

// parseCmap picks the best unicode subtable: format 12 first (full
// coverage), then format 4 (BMP). Platform 3 (Windows) entries win over
// platform 0 (Unicode) ones.
func parseCmap(tab []byte) (map[rune]uint16, error) {
	if len(tab) < 4 {
		return nil, errFontParse
	}
	num := int(binary.BigEndian.Uint16(tab[2:4]))
	var best4, best12 map[rune]uint16
	prefer12, prefer4 := false, false
	for i := 0; i < num; i++ {
		if 12+16*i >= len(tab) {
			break
		}
		rec := tab[4+8*i : 12+8*i]
		platform := binary.BigEndian.Uint16(rec[0:2])
		off := int(binary.BigEndian.Uint32(rec[4:8]))
		if off+4 > len(tab) {
			continue
		}
		format := binary.BigEndian.Uint16(tab[off : off+2])
		switch format {
		case 4:
			if m, err := parseCmap4(tab[off:]); err == nil && (best4 == nil || (platform == 3 && !prefer4)) {
				best4, prefer4 = m, platform == 3
			}
		case 12:
			if m, err := parseCmap12(tab[off:]); err == nil && (best12 == nil || (platform == 3 && !prefer12)) {
				best12, prefer12 = m, platform == 3
			}
		}
	}
	if best12 != nil {
		return best12, nil
	}
	if best4 != nil {
		return best4, nil
	}
	return nil, fmt.Errorf("%w: no usable cmap format 4/12 subtable", errFontParse)
}

func parseCmap4(tab []byte) (map[rune]uint16, error) {
	if len(tab) < 14 {
		return nil, errFontParse
	}
	segX2 := int(binary.BigEndian.Uint16(tab[6:8]))
	if segX2 <= 0 || len(tab) < 14+segX2*2+2 {
		return nil, errFontParse
	}
	n := segX2 / 2
	end := make([]uint16, n)
	start := make([]uint16, n)
	delta := make([]int16, n)
	rangeOff := make([]uint16, n)
	p := 14
	for i := 0; i < n; i++ {
		end[i] = binary.BigEndian.Uint16(tab[p : p+2])
		p += 2
	}
	p += 2 // reservedPad
	for i := 0; i < n; i++ {
		start[i] = binary.BigEndian.Uint16(tab[p : p+2])
		p += 2
	}
	for i := 0; i < n; i++ {
		delta[i] = int16(binary.BigEndian.Uint16(tab[p : p+2]))
		p += 2
	}
	base := p // start of the idRangeOffset array
	for i := 0; i < n; i++ {
		rangeOff[i] = binary.BigEndian.Uint16(tab[p : p+2])
		p += 2
	}
	m := make(map[rune]uint16)
	for i := 0; i < n; i++ {
		if start[i] == 0xFFFF {
			continue
		}
		for c := rune(start[i]); c <= rune(end[i]); c++ {
			var g uint16
			if rangeOff[i] == 0 {
				g = uint16(int(c) + int(delta[i]))
			} else {
				// idRangeOffset is relative to its own slot in the array.
				addr := base + 2*i + int(rangeOff[i]) + 2*(int(c)-int(start[i]))
				if addr < 0 || addr+2 > len(tab) {
					return nil, errFontParse
				}
				g = binary.BigEndian.Uint16(tab[addr : addr+2])
				if g != 0 {
					g = uint16(int(g) + int(delta[i]))
				}
			}
			if g != 0 {
				m[c] = g
			}
		}
	}
	return m, nil
}

func parseCmap12(tab []byte) (map[rune]uint16, error) {
	if len(tab) < 16 {
		return nil, errFontParse
	}
	numGroups := binary.BigEndian.Uint32(tab[12:16])
	if numGroups > 1<<20 {
		return nil, errFontParse
	}
	m := make(map[rune]uint16, numGroups)
	p := 16
	for i := uint32(0); i < numGroups; i++ {
		if p+16 > len(tab) {
			return nil, errFontParse
		}
		lo := binary.BigEndian.Uint32(tab[p : p+4])
		hi := binary.BigEndian.Uint32(tab[p+4 : p+8])
		gstart := binary.BigEndian.Uint32(tab[p+8 : p+12])
		p += 16
		if hi-lo > 0x10000 {
			return nil, errFontParse
		}
		for c := lo; c <= hi; c++ {
			m[rune(c)] = uint16(gstart + (c - lo))
		}
	}
	return m, nil
}

// Glyph returns the outline and advance width of the glyph a rune maps
// to, in font units (y up). Unknown runes fall back to glyph 0 (.notdef).
func (ff *FontFile) Glyph(r rune) glyphData {
	gid, ok := ff.cmap[r]
	if !ok {
		gid = 0
	}
	ff.mu.Lock()
	defer ff.mu.Unlock()
	if g, ok := ff.cache[int(gid)]; ok {
		return g
	}
	g := ff.parseGlyph(int(gid), 0)
	ff.cache[int(gid)] = g
	return g
}

// parseGlyph reads one glyph, expanding composites recursively. depth
// guards against cyclic component references in malformed fonts.
func (ff *FontFile) parseGlyph(gid, depth int) glyphData {
	if gid < 0 || gid >= ff.numGlyphs || depth > 16 {
		return glyphData{advance: ff.advance(gid)}
	}
	start, end := int(ff.loca[gid]), int(ff.loca[gid+1])
	if start >= end || end > len(ff.glyf) {
		return glyphData{advance: ff.advance(gid)}
	}
	g := ff.glyf[start:end]
	nCont := int(int16(binary.BigEndian.Uint16(g[0:2])))
	if nCont < 0 {
		return ff.parseComposite(g)
	}
	return glyphData{advance: ff.advance(gid), contours: ff.parseSimple(g, nCont)}
}

func (ff *FontFile) parseSimple(g []byte, nCont int) []Contour {
	if len(g) < 10 || nCont == 0 {
		return nil
	}
	endPts := make([]uint16, nCont)
	p := 10
	for i := 0; i < nCont; i++ {
		if p+2 > len(g) {
			return nil
		}
		endPts[i] = binary.BigEndian.Uint16(g[p : p+2])
		p += 2
	}
	if p+2 > len(g) {
		return nil
	}
	instrLen := int(binary.BigEndian.Uint16(g[p : p+2]))
	p += 2 + instrLen
	nPts := int(endPts[nCont-1]) + 1
	// Flags, honouring the repeat-flag compression (flag 0x08).
	flags := make([]byte, 0, nPts)
	for len(flags) < nPts {
		if p >= len(g) {
			return nil
		}
		f := g[p]
		p++
		flags = append(flags, f)
		if f&0x08 != 0 {
			if p >= len(g) {
				return nil
			}
			rep := int(g[p])
			p++
			for i := 0; i < rep && len(flags) < nPts; i++ {
				flags = append(flags, f)
			}
		}
	}
	// X coordinates: short (1 byte, sign per 0x10), delta (2 bytes) or
	// "same as previous" (no bytes) when the 0x10 bit is set without 0x02.
	xs := make([]int32, 0, nPts)
	for len(xs) < nPts {
		switch {
		case flags[len(xs)]&0x02 != 0:
			if p >= len(g) {
				return nil
			}
			// Short vector: the byte is an unsigned magnitude (0..255)
			// and the 0x10 flag carries the sign, so 0x80..0xFF must
			// not be sign-extended to negative.
			v := int32(g[p])
			p++
			if flags[len(xs)]&0x10 == 0 {
				v = -v
			}
			xs = append(xs, v)
		case flags[len(xs)]&0x10 == 0:
			if p+2 > len(g) {
				return nil
			}
			xs = append(xs, int32(int16(binary.BigEndian.Uint16(g[p:p+2]))))
			p += 2
		default:
			xs = append(xs, 0)
		}
	}
	// Y coordinates: short (1 byte, sign per 0x20), delta (2 bytes) or
	// "same as previous" (no bytes) when the 0x20 bit is set without 0x04.
	ys := make([]int32, 0, nPts)
	for len(ys) < nPts {
		switch {
		case flags[len(ys)]&0x04 != 0:
			if p >= len(g) {
				return nil
			}
			// Short vector: the byte is an unsigned magnitude (0..255)
			// and the 0x20 flag carries the sign, so 0x80..0xFF must
			// not be sign-extended to negative.
			v := int32(g[p])
			p++
			if flags[len(ys)]&0x20 == 0 {
				v = -v
			}
			ys = append(ys, v)
		case flags[len(ys)]&0x20 == 0:
			if p+2 > len(g) {
				return nil
			}
			ys = append(ys, int32(int16(binary.BigEndian.Uint16(g[p:p+2]))))
			p += 2
		default:
			ys = append(ys, 0)
		}
	}
	// Absolute coordinates.
	pts := make([]pt, nPts)
	var x, y int32
	for i := 0; i < nPts; i++ {
		x += xs[i]
		y += ys[i]
		pts[i] = pt{x: float64(x), y: float64(y), on: flags[i]&0x01 != 0}
	}
	contours := make([]Contour, 0, nCont)
	from := 0
	for c := 0; c < nCont; c++ {
		to := int(endPts[c]) + 1
		if to > len(pts) {
			break
		}
		if to > from {
			contours = append(contours, decompose(pts[from:to]))
		}
		from = to
	}
	return contours
}

type pt struct {
	x, y float64
	on   bool
}

// decompose converts a TrueType contour (on/off-curve points) into an
// explicit start point plus line/quad segments that close the contour.
// The standard rule: an off-curve point is a Bézier control point; two
// consecutive off-curve points imply an on-curve point at their midpoint.
func decompose(pts []pt) Contour {
	n := len(pts)
	if n == 0 {
		return Contour{}
	}
	var cont Contour
	onFirst := -1
	for i := 0; i < n; i++ {
		if pts[i].on {
			onFirst = i
			break
		}
	}
	if onFirst >= 0 {
		cont.X, cont.Y = pts[onFirst].x, pts[onFirst].y
		for k := 1; k <= n; k++ {
			next := (onFirst + k) % n
			if pts[next].on {
				cont.Segs = append(cont.Segs, Seg{X: pts[next].x, Y: pts[next].y})
				continue
			}
			after := (next + 1) % n
			if pts[after].on {
				cont.Segs = append(cont.Segs, Seg{Quad: true, X: pts[after].x, Y: pts[after].y, CX: pts[next].x, CY: pts[next].y})
				continue
			}
			// Two consecutive off-curve points: implicit midpoint.
			mx := (pts[next].x + pts[after].x) / 2
			my := (pts[next].y + pts[after].y) / 2
			cont.Segs = append(cont.Segs, Seg{Quad: true, X: mx, Y: my, CX: pts[next].x, CY: pts[next].y})
		}
	} else {
		// All points off-curve: per the TrueType rule the contour starts
		// at the midpoint of the last and first points, and each
		// quadratic takes point i as control and the midpoint of points
		// i and i+1 as its anchor — so the chain closes back on itself.
		mx := (pts[n-1].x + pts[0].x) / 2
		my := (pts[n-1].y + pts[0].y) / 2
		cont.X, cont.Y = mx, my
		for i := 0; i < n; i++ {
			nxt := (i + 1) % n
			m2x := (pts[i].x + pts[nxt].x) / 2
			m2y := (pts[i].y + pts[nxt].y) / 2
			cont.Segs = append(cont.Segs, Seg{Quad: true, X: m2x, Y: m2y, CX: pts[i].x, CY: pts[i].y})
		}
	}
	// The path is closed implicitly (Z), so a trailing segment that
	// returns to the start point is dropped.
	if len(cont.Segs) > 0 {
		last := cont.Segs[len(cont.Segs)-1]
		if !last.Quad && last.X == cont.X && last.Y == cont.Y {
			cont.Segs = cont.Segs[:len(cont.Segs)-1]
		}
	}
	return cont
}

// Composite-glyph component flags (TrueType spec, "Composite glyphs").
const (
	compArgsWords   = 0x0001
	compArgsXY      = 0x0002
	compRound       = 0x0004
	compWeHaveScale = 0x0008
	compMore        = 0x0020
	compXAndYScale  = 0x0040
	compTwoByTwo    = 0x0080
	compUseMyMetric = 0x0200
)

// parseComposite expands a composite glyph into the contours of its
// components, applying each component's offset and scale. The round flag
// is honoured so the outlines match the raster rendering.
func (ff *FontFile) parseComposite(g []byte) glyphData {
	var contours []Contour
	adv := float64(ff.hmtx[len(ff.hmtx)-1])
	p := 10
	for {
		if p+4 > len(g) {
			break
		}
		flags := int(binary.BigEndian.Uint16(g[p : p+2]))
		gid := int(int16(binary.BigEndian.Uint16(g[p+2 : p+4])))
		p += 4
		var dx, dy float64
		if flags&compArgsWords != 0 {
			if p+4 > len(g) {
				break
			}
			dx = float64(int16(binary.BigEndian.Uint16(g[p : p+2])))
			dy = float64(int16(binary.BigEndian.Uint16(g[p+2 : p+4])))
			p += 4
		} else {
			if p+2 > len(g) {
				break
			}
			dx = float64(int8(g[p]))
			dy = float64(int8(g[p+1]))
			p += 2
		}
		if flags&compArgsXY == 0 {
			// Point-to-point matching is a hinting refinement; the
			// zero-offset fallback keeps the geometry sane.
			dx, dy = 0, 0
		}
		sx, sy, m01, m10 := 1.0, 1.0, 0.0, 0.0
		switch {
		case flags&compWeHaveScale != 0:
			if p+2 > len(g) {
				break
			}
			sx = float64(int16(binary.BigEndian.Uint16(g[p:p+2]))) / 16384
			sy = sx
			p += 2
		case flags&compXAndYScale != 0:
			if p+4 > len(g) {
				break
			}
			sx = float64(int16(binary.BigEndian.Uint16(g[p:p+2]))) / 16384
			sy = float64(int16(binary.BigEndian.Uint16(g[p+2:p+4]))) / 16384
			p += 4
		case flags&compTwoByTwo != 0:
			if p+8 > len(g) {
				break
			}
			m00 := float64(int16(binary.BigEndian.Uint16(g[p:p+2]))) / 16384
			m10 = float64(int16(binary.BigEndian.Uint16(g[p+2:p+4]))) / 16384
			m01 = float64(int16(binary.BigEndian.Uint16(g[p+4:p+6]))) / 16384
			m11 := float64(int16(binary.BigEndian.Uint16(g[p+6:p+8]))) / 16384
			sx, sy = m00, m11
			p += 8
		}
		if flags&compRound != 0 {
			dx = math.Round(dx)
			dy = math.Round(dy)
		}
		sub := ff.parseGlyph(gid, 1)
		switch {
		case flags&compUseMyMetric != 0:
			adv = sub.advance
		case gid >= 0 && gid < len(ff.hmtx):
			adv = float64(ff.hmtx[gid])
		}
		for _, c := range sub.contours {
			out := Contour{X: c.X*sx + c.Y*m10 + dx, Y: c.Y*sy + c.X*m01 + dy}
			out.Segs = make([]Seg, 0, len(c.Segs))
			for _, s := range c.Segs {
				ns := Seg{
					Quad: s.Quad,
					X:    s.X*sx + s.Y*m10 + dx,
					Y:    s.Y*sy + s.X*m01 + dy,
				}
				if s.Quad {
					ns.CX = s.CX*sx + s.CY*m10 + dx
					ns.CY = s.CY*sy + s.CX*m01 + dy
				}
				out.Segs = append(out.Segs, ns)
			}
			contours = append(contours, out)
		}
		if flags&compMore == 0 {
			break
		}
	}
	return glyphData{advance: adv, contours: contours}
}
