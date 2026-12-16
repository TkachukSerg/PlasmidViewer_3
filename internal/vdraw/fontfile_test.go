package vdraw

// fontfile_test.go pins the TrueType glyf decoder against reference
// outlines dumped with fontTools for the two packaged faces.

import (
	"fmt"
	"math"
	"testing"
)

type refSeg struct {
	quad         bool
	x, y, cx, cy float64
}

type refContour struct {
	x, y float64
	segs []refSeg
}

// normalizeContours converts decoded contours to refContour, dropping the
// zero-length line segments the decoder emits at on-curve junctions where a
// quadratic already landed. Those connectors carry no geometry and are not
// part of what this test pins.
func normalizeContours(cs []Contour) []refContour {
	out := make([]refContour, 0, len(cs))
	for _, c := range cs {
		nc := refContour{x: c.X, y: c.Y}
		px, py := c.X, c.Y
		for _, s := range c.Segs {
			if !s.Quad && s.CX == 0 && s.CY == 0 && s.X == px && s.Y == py {
				continue
			}
			nc.segs = append(nc.segs, refSeg{quad: s.Quad, x: s.X, y: s.Y, cx: s.CX, cy: s.CY})
			px, py = s.X, s.Y
		}
		out = append(out, nc)
	}
	return out
}

func qseg(x, y, cx, cy float64) refSeg { return refSeg{quad: true, x: x, y: y, cx: cx, cy: cy} }
func lseg(x, y float64) refSeg         { return refSeg{x: x, y: y} }
func refc(x, y float64, segs ...refSeg) refContour {
	return refContour{x: x, y: y, segs: segs}
}

// TestGlyphContoursMatchReferenceOutlines compares decoded contours in font
// units with outlines dumped from the same font files using fontTools.
//
// The digits and Latin letters exercise short-vector deltas whose magnitude
// byte has the high bit set (0x80..0xFF): those bytes are unsigned magnitudes
// whose sign comes from the point flags, so sign-extending them flips the
// affected coordinates by 256 and shreds the glyph in exported PDFs.
// U+2116 (DejaVu Sans Mono) contributes contours whose points are all
// off-curve, pinning the implicit-on-curve midpoint decomposition.
func TestGlyphContoursMatchReferenceOutlines(t *testing.T) {
	cases := []struct {
		kind FontKind
		r    rune
		want []refContour
	}{
		{FontLabel, 'A', []refContour{
			refc(545, 0, lseg(459, 221), lseg(176, 221), lseg(91, 0), lseg(0, 0), lseg(279, 717), lseg(360, 717), lseg(638, 0)),
			refc(432, 301, lseg(352, 517), qseg(342, 546, 349, 525), qseg(328.5, 589.5, 335, 567), qseg(318, 624, 322, 612), qseg(301.5, 563.5, 310, 593), qseg(287, 517, 293, 534), lseg(206, 301)),
		}},
		{FontLabel, '0', []refContour{
			refc(523, 358, qseg(499, 160, 523, 242), qseg(422.5, 34, 475, 78), qseg(285, -10, 370, -10), qseg(106.5, 87.5, 164, -10), qseg(49, 358, 49, 185), qseg(72.5, 556, 49, 474), qseg(148, 681.5, 96, 638), qseg(285, 725, 200, 725), qseg(464, 628.5, 405, 725), qseg(523, 358, 523, 532)),
			refc(137, 358, qseg(170.5, 138, 137, 211), qseg(285, 65, 204, 65), qseg(399.5, 137.5, 365, 65), qseg(434, 358, 434, 210), qseg(399.5, 577, 434, 504), qseg(285, 650, 365, 650), qseg(170.5, 577, 204, 650), qseg(137, 358, 137, 504)),
		}},
		{FontLabel, 'Я', []refContour{
			refc(312, 296, lseg(127, 0), lseg(22, 0), lseg(222, 312), qseg(150.5, 347, 184, 324), qseg(96, 410, 117, 370), qseg(75, 514, 75, 450), qseg(141.5, 662.5, 75, 611), qseg(342, 714, 208, 714), lseg(542, 714), lseg(542, 0), lseg(452, 0), lseg(452, 296)),
			refc(452, 637, lseg(344, 637), qseg(213, 607.5, 258, 637), qseg(168, 510, 168, 578), qseg(212, 408, 168, 444), qseg(348, 372, 256, 372), lseg(452, 372)),
		}},
		{FontMono, '0', []refContour{
			refc(483, 750, qseg(521.5, 845, 483, 805), qseg(614, 885, 560, 885), qseg(710, 845, 670, 885), qseg(750, 750, 750, 805), qseg(710.5, 655, 750, 694), qseg(614, 616, 671, 616), qseg(520.5, 654, 558, 616), qseg(483, 750, 483, 692)),
			refc(616, 1360, qseg(405.5, 1208, 475, 1360), qseg(336, 745, 336, 1056), qseg(405.5, 283, 336, 435), qseg(616, 131, 475, 131), qseg(827.5, 283, 758, 131), qseg(897, 745, 897, 435), qseg(827.5, 1208, 897, 1056), qseg(616, 1360, 758, 1360)),
			refc(616, 1520, qseg(977.5, 1324, 855, 1520), qseg(1100, 745, 1100, 1128), qseg(977.5, 167, 1100, 363), qseg(616, -29, 855, -29), qseg(255, 167, 377, -29), qseg(133, 745, 133, 363), qseg(255, 1324, 133, 1128), qseg(616, 1520, 377, 1520)),
		}},
		{FontMono, '8', []refContour{
			refc(616, 709, qseg(407.5, 633.5, 481, 709), qseg(334, 420, 334, 558), qseg(408.5, 205.5, 334, 282), qseg(616, 129, 483, 129), qseg(825.5, 204.5, 752, 129), qseg(899, 420, 899, 280), qseg(824.5, 633, 899, 557), qseg(616, 709, 750, 709)),
			refc(440, 793, qseg(238.5, 916, 311, 826), qseg(166, 1133, 166, 1006), qseg(287, 1415.5, 166, 1311), qseg(616, 1520, 408, 1520), qseg(946, 1415.5, 825, 1520), qseg(1067, 1133, 1067, 1311), qseg(994.5, 916, 1067, 1006), qseg(793, 793, 922, 826), qseg(1022.5, 660, 943, 760), qseg(1102, 401, 1102, 560), qseg(973, 85, 1102, 199), qseg(616, -29, 844, -29), qseg(259.5, 84.5, 388, -29), qseg(131, 399, 131, 198), qseg(210.5, 659.5, 131, 559), qseg(440, 793, 290, 760)),
			refc(367, 1114, qseg(431, 931, 367, 994), qseg(616, 868, 495, 868), qseg(802, 931, 738, 868), qseg(866, 1114, 866, 994), qseg(802.5, 1300, 866, 1236), qseg(616, 1364, 739, 1364), qseg(431, 1299.5, 495, 1364), qseg(367, 1114, 367, 1235)),
		}},
		{FontMono, '№', []refContour{
			refc(869, 513, qseg(1046, 780, 869, 780), qseg(1223, 513, 1223, 780), qseg(1046, 246, 1223, 246), qseg(869, 513, 869, 246)),
			refc(1046, 651, qseg(996, 513, 996, 651), qseg(1046, 375, 996, 375), qseg(1097, 513, 1097, 375), qseg(1046, 651, 1097, 651)),
			refc(869, 148, lseg(1223, 148), lseg(1223, 0), lseg(869, 0)),
			refc(133, 305, lseg(133, 1493), lseg(378, 1493), lseg(582, 294), lseg(582, 1188), qseg(625.5, 1406, 582, 1319), qseg(889, 1493, 669, 1493), lseg(889, 1309), qseg(785, 1278, 804, 1309), qseg(766, 1188, 766, 1247), lseg(766, 0), lseg(521, 0), lseg(317, 1199), lseg(317, 305), qseg(273.5, 87, 317, 174), qseg(10, 0, 230, 0), lseg(10, 184), qseg(114, 215, 95, 184), qseg(133, 305, 133, 246)),
		}},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("font=%d,%q", tc.kind, tc.r), func(t *testing.T) {
			ff, err := FontFileFor(tc.kind)
			if err != nil {
				t.Fatal(err)
			}
			got := normalizeContours(ff.Glyph(tc.r).contours)
			if len(got) != len(tc.want) {
				t.Fatalf("contour count = %d, want %d", len(got), len(tc.want))
			}
			for ci, wc := range tc.want {
				gc := got[ci]
				if math.Abs(gc.x-wc.x) > 1e-6 || math.Abs(gc.y-wc.y) > 1e-6 {
					t.Errorf("contour %d start = (%g, %g), want (%g, %g)", ci, gc.x, gc.y, wc.x, wc.y)
					continue
				}
				if len(gc.segs) != len(wc.segs) {
					t.Errorf("contour %d segment count = %d, want %d", ci, len(gc.segs), len(wc.segs))
					continue
				}
				for si, ws := range wc.segs {
					gs := gc.segs[si]
					if gs.quad != ws.quad {
						t.Errorf("contour %d seg %d quad = %v, want %v", ci, si, gs.quad, ws.quad)
						continue
					}
					if math.Abs(gs.x-ws.x) > 1e-6 || math.Abs(gs.y-ws.y) > 1e-6 ||
						math.Abs(gs.cx-ws.cx) > 1e-6 || math.Abs(gs.cy-ws.cy) > 1e-6 {
						t.Errorf("contour %d seg %d = (%v %g %g %g %g), want (%v %g %g %g %g)",
							ci, si, gs.quad, gs.x, gs.y, gs.cx, gs.cy,
							ws.quad, ws.x, ws.y, ws.cx, ws.cy)
					}
				}
			}
		})
	}
}
