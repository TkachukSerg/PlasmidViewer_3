// Package ui assembles the Fyne window: the map widget, the two-strand
// details panel and the shared selection/view controller. Geometry and
// rendering live in internal/mapgeom and internal/maprender; this package
// only wires events and layout.
package ui

import (
	"fmt"
	"image/color"
	"math"
	"sort"
	"strings"

	"fyne.io/fyne/v2"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/dnadata"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/mapgeom"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/maprender"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/rencat"
	"github.com/TkachukSerg/PlasmidViewer_2/internal/seqsearch"
)

// Mode selects the overview geometry.
type Mode int

const (
	// ModeRing shows the circular map.
	ModeRing Mode = iota
	// ModeLine shows the proportional linear map.
	ModeLine
)

// Sequence-scale bounds of the details panel zoom, in percent of the
// default column width (100 = one base per monospace glyph advance).
const (
	// SeqScaleMin is the smallest «Масштаб последовательности» value; below
	// the compact threshold the panel hides base letters but keeps the
	// ruler, annotation bands and selection.
	SeqScaleMin = 20
	// SeqScaleDefault keeps the panel's original appearance.
	SeqScaleDefault = 100
	// SeqScaleMax is the largest value: wide columns with readable letters.
	SeqScaleMax = 300
)

// Bounds of the two restriction spacing sliders of the «Вид» tab, in
// logical pixels of extra spacing over the default layout (0 keeps the
// current layout exactly). The minimums are the tightest values that keep
// the drawn geometry safe, measured against the actual painted footprints
// rather than the reserved track gaps:
//   - the label minimum is the flush floor itself: for negative gaps the
//     ring label clamps radially out to contact the conservative box of
//     its own diamond (clampLabelBaseToMark) and the linear label clamps
//     at the diamond tip; both bottom out at -3, where the clearance
//     padding is already zero, so deeper positions would be inert — the
//     slider stops at the floor, not beyond it.
//   - the track minimum allows a request down to -40, but the applied
//     offset is clamped track-wide by the painted-envelope floor
//     (mapgeom.clampTrackOffset), so extreme inward requests saturate
//     there and the marks can never be buried: arcs with arrow heads
//     paint the head envelope 3 px (circHeadOverhang) beyond the band,
//     where the diamond tip (R = 4) sits exactly flush at -6 — the
//     fallback held for collision-prone geometry; headless bands and
//     site-lane geometries paint their envelopes farther inside, so
//     deeper requests keep applying with clearance to spare until
//     their own envelope floors them. The highlight bands follow the
//     applied offset, never the raw request.
//     (A selected head's own 1.6 px halo already overlaps a flush tip;
//     that overlap predates this change and is not made worse.)
//
// The maximums keep the offsets within a range the widget can still show
// — a label pushed past the widget edge is omitted with the hover tooltip
// as its fallback.
const (
	// RestrictionLabelOffsetMin is the smallest «отступ подписи» value:
	// the flush floor the label clamp bottoms out at.
	RestrictionLabelOffsetMin = -3
	// RestrictionLabelOffsetMax is the largest «отступ подписи» value.
	RestrictionLabelOffsetMax = 40
	// RestrictionTrackOffsetMin is the smallest «отступ дорожки» request;
	// extreme inward requests saturate at the painted-envelope floor
	// (above), so the marks can never be buried.
	RestrictionTrackOffsetMin = -40
	// RestrictionTrackOffsetMax is the largest «отступ дорожки» value.
	RestrictionTrackOffsetMax = 40
)

// Controller holds the state shared by the map and the details panel: the
// record, the overview mode, the selected feature and the linear window.
// It is only used from the Fyne UI thread. The displayed record is swapped
// atomically through SetRecord; records themselves are treated as
// immutable — neither SetRecord nor SetMode mutates a record's topology.
type Controller struct {
	rec       *dnadata.Record
	mode      Mode
	selected  string
	view      mapgeom.View
	listeners []func()

	// rotation is the display-only view angle of the ring overview, in
	// radians, clockwise-positive (the screen-space convention of
	// mapgeom.Options.Angle), wrapped to [0, 2π) by SetRotation. It turns
	// the whole circular map about its centre and nothing else: no record,
	// selection, search or matching state changes with it, and the linear
	// mode ignores it. It is per-window presentation state like the
	// interface language: SetMode and SetLanguage keep it, a record
	// replacement resets it to zero. The value itself is the ring layout
	// cache key — there is no separate version counter, because the angle
	// is the state.
	rotation float64

	// info is the import provenance of the displayed record (spec §5):
	// the detected source format and the load warnings that belong to it.
	// It belongs to the record like the search state: every commit point
	// replaces it atomically with the record, so provenance never leaks
	// across record switches.
	info RecordInfo

	// Details-panel view settings: the sequence zoom in percent of the
	// default column width, the complement row, the coordinate labels and
	// the protein strip's presentation. They are user preferences, not
	// record state: SetRecord keeps them.
	seqScalePct    int
	showComplement bool
	showCoords     bool
	// protThreeLetter switches the protein strip's letters between the
	// one-letter and the three-letter display codes; protTerminals shows
	// or hides both terminal N/C markers with a single toggle. The defaults
	// are the one-letter display with both markers shown.
	protThreeLetter bool
	protTerminals   bool

	// Restriction spacing preferences (Settings → «Вид»): restrLabelOffset
	// is the extra distance, in logical pixels, between a restriction mark
	// and its displayed enzyme-name label (ring: radial, linear:
	// horizontal); restrTrackOffset is the extra radial distance between
	// the restriction-mark track and the outer annotation tracks on the
	// ring only. Both are display-only view settings like the ones above:
	// they change no record, match or selection, and SetRecord keeps them.
	// The zero values keep the current layout exactly.
	restrLabelOffset int
	restrTrackOffset int

	// lang is the interface language of the window (locale.go). Like the
	// details-panel settings above it is a user preference, not record
	// state: SetRecordWithInfo keeps it. NewController starts every
	// window in English — the final-phase startup default; the zero
	// value stays Russian, the legacy phase-1 default and the unknown-
	// language fallback of the locale tables.
	lang Language

	// win is the window the content is shown in: presentation wiring
	// like lang, attached once after the window is built (SetWindow).
	// The «О программе» tab (about.go) parents its modal credit dialog
	// to it; a controller built without a window simply has none — the
	// dialog then has nothing to open over.
	win fyne.Window

	// complement caches the complementary strand of the current record;
	// SetRecord clears it, so the whole-record walk runs once per record,
	// not per repaint.
	complement string
	compReady  bool

	// Search state (spec §7): the normalized query, its matches, the
	// current ordinal (-1 when there is no current match) and a version
	// counter bumped on every search change. The version is the cache key
	// for the match highlights: a new search with the same match count
	// must still rebuild the layouts. The state belongs to the record:
	// SetRecord clears it; the display mode never changes the search
	// topology, which is fixed by the record.
	searchQ       string
	searchMatches []seqsearch.Match
	searchCur     int
	searchVer     int

	// Annotation-search state (spec §3): the trimmed query and the matched
	// features in record order. Like the sequence search it belongs to the
	// record: SetRecord clears it.
	annQ       string
	annResults []dnadata.Feature

	// Annotation-layer visibility (spec §6): the single source of truth is
	// annHidden, the set of feature IDs hidden by the «Слои аннотаций»
	// toggles — the bulk group toggles expand to every feature ID of the
	// group, the per-item «Элементы» list toggles single IDs. Group
	// visibility is derived from it: a group is hidden only when every
	// feature of the group is hidden, and annGroupCounts caches the
	// per-group hidden and total counts so AnnGroupVisible answers in O(1)
	// after one O(N) pass per version. The map is never mutated in place:
	// every effective change installs a new map, so the snapshot
	// HiddenFeatureIDs handed to a consumer stays immutable for as long as
	// that consumer keeps it. Groups are derived from the record's own
	// metadata — the imported feature type for the generic groups, the
	// explicit site key classification (dnadata.IsSiteType) for the site
	// group — so the state belongs to the record: SetRecordWithInfo resets
	// it to all-visible — carrying hidden IDs across different records
	// would silently hide data in the new one. annVer counts visibility
	// changes and record replacements as the layout-cache key.
	annHidden map[string]bool
	annVer    int

	// annGroupCounts caches the per-group feature counts the derived group
	// visibility reads: annGroupTotal counts every feature of each group
	// key, annGroupHidden the hidden ones. Both are built in one O(N) pass
	// and reused while the record and annVer stay the same, so no query
	// rescans the record per group. Like the rest of the layer state the
	// cache belongs to the record: SetRecordWithInfo drops it.
	annGroupCacheVer int
	annGroupCacheRec *dnadata.Record
	annGroupHidden   map[string]int
	annGroupTotal    map[string]int

	// Display colours of the annotation layers (Settings → «Слои»):
	// the one opaque colour per group, used uniformly for every feature
	// of the group on the ring, the linear overview and the details
	// panel — the record itself is never mutated. Like the visibility
	// the colours belong to the record: SetRecordWithInfo resets them
	// to the deterministic defaults (see layercolors.go). annColors is
	// computed lazily from the record's own feature colours and
	// annColorVer counts colour changes and record replacements as the
	// layout-cache key, exactly like annVer does for visibility.
	annColors   map[string]color.RGBA
	annColorVer int

	// Restriction-layer state (spec §8): the loaded enzyme catalog, its
	// load error when the file is missing or invalid (the layer is then
	// disabled and the rest of the viewer keeps working), the per-enzyme
	// visibility shown map (nil means every enzyme hidden — the initial
	// state the spec requires), the change version counting every
	// catalog, visibility and record change as the layout-cache key (the
	// pane's per-enzyme occurrence counts are record-bound too), and the
	// cached visible occurrences of the last record. Unlike the annotation
	// layers the visibility is a per-enzyme preference that survives a
	// record replacement: the occurrences themselves are record-bound and
	// SetRecordWithInfo drops the cache, never the toggles.
	//
	// restrHits memoises the occurrences of single enzymes for one record
	// (restrHitRec): a visibility toggle re-composes the placement from
	// the memo instead of rescanning the sequence for every enzyme, and
	// an enzyme is scanned only when it is first shown. Both are dropped
	// on record replacement (lazily, when another record is composed)
	// and on catalog replacement.
	restrCat    *rencat.Catalog
	restrErr    *rencat.LoadError
	restrShown  map[string]bool
	restrVer    int
	restrSites  []mapgeom.RestrictionSite
	restrSitesR *dnadata.Record
	restrSitesV int
	restrHits   map[string][]rencat.Hit
	restrHitRec *dnadata.Record

	// Jump state (spec §3): the marker range of the last valid coordinate
	// jump (zero-based half-open; inactive when End <= Start), with a
	// version counter bumped on every marker change as the layout cache
	// key. Both belong to the record: SetRecord clears the marker, the
	// display mode never changes it. selVer counts SelectReveal calls so
	// the details panel can re-scroll to an already-selected feature.
	navRange dnadata.Interval
	navVer   int
	selVer   int

	// detailsRange is the half-open record-space range [Start, End) of the
	// bases the details panel actually paints (the overview↔details link,
	// first slice; inactive when End <= Start). The panel publishes it from
	// its rendered row bounds after every generate pass, and SetRecordWithInfo
	// clears it so a range never outlives its record. detailsVer counts the
	// changes as the linear layout-cache key, like the search and jump
	// versions. The marker itself is display-only: it never changes the map
	// window, the selection or the zoom; only dragging it (second slice) scrolls
	// the details panel, which republishes the range from its rendered rows.
	detailsRange dnadata.Interval
	detailsVer   int

	// Render dependencies registered by the window content for the export
	// workflow (export.go): the packaged faces behind the layout label
	// measurements, the details panel whose current fragment the
	// «Фрагмент панели» export draws, and the map widget whose cached
	// layouts the two map exports draw. All are window presentation state
	// like the interface language: SetRecord keeps them, and a controller
	// built outside a window simply has none — the export then falls back
	// to the layouts' own measurement fallback and reports the fragment
	// or the map as unavailable.
	faces *maprender.Faces
	panel *DetailsPanel
	mapw  *MapWidget
}

// NewController creates a controller for rec in ring mode with the full
// linear window and no selection. The interface language starts in
// English — the final-phase startup default — and is a user preference
// like the view settings above: SetLanguage switches it and record
// replacement keeps it.
func NewController(rec *dnadata.Record) *Controller {
	return &Controller{
		rec: rec, view: mapgeom.FullView(rec.Length()),
		seqScalePct: SeqScaleDefault, showComplement: true, showCoords: true,
		protTerminals: true, searchCur: -1, lang: LanguageEnglish,
	}
}

// SetRecord replaces the displayed record. The record's provenance is not
// tracked on this path: the displayed info resets to an unknown source, so
// a record committed without provenance never inherits the previous one's
// format or warnings. Use SetRecordWithInfo to commit a record together
// with its provenance.
func (c *Controller) SetRecord(rec *dnadata.Record) {
	c.SetRecordWithInfo(rec, RecordInfo{})
}

// SetRecordWithInfo replaces the displayed record together with its import
// provenance — the single commit point of the open workflow. The selection,
// the linear window, the ring rotation, the cached complement and the
// previous provenance are reset, the overview mode follows the new record's
// topology, and listeners are notified once; the details-panel view settings
// (sequence scale, complement, coordinates) and the interface language are
// user preferences and survive. It must run on the Fyne UI thread; callers coming from a
// dialog callback or another goroutine have to defer to it with fyne.Do.
// The protein strip presentation settings (three-letter codes, terminal
// markers) are user preferences too and survive.
func (c *Controller) SetRecordWithInfo(rec *dnadata.Record, info RecordInfo) {
	c.rec = rec
	c.info = info
	c.selected = ""
	c.view = mapgeom.FullView(rec.Length())
	// The ring rotation is a view of the old record's ring: the new record
	// starts at the canonical orientation.
	c.rotation = 0
	c.complement = ""
	c.compReady = false
	c.mode = naturalMode(rec.Topology)
	// The search belongs to the old record: results computed against it
	// are dropped, exactly like the selection.
	c.searchQ = ""
	c.searchMatches = nil
	c.searchCur = -1
	c.searchVer++
	// The annotation search and the navigation marker belong to the old
	// record too: stale results and the jump marker are dropped.
	c.annQ = ""
	c.annResults = nil
	c.navRange = dnadata.Interval{}
	c.navVer++
	// The details-panel range belongs to the old record too: the marker is
	// cleared here and republished by the panel's next generate pass, so a
	// stale range never outlives its record.
	c.detailsRange = dnadata.Interval{}
	c.detailsVer++
	// The annotation layers are derived from the old record's feature
	// types: the toggles reset to all-visible for the new record and the
	// version invalidates the cached layouts. The layer display colours
	// reset to the deterministic defaults the same way: inheriting
	// per-record colours would carry the old record's palette into the
	// new one.
	c.annHidden = nil
	c.annVer++
	c.annGroupCacheRec = nil
	c.annGroupHidden = nil
	c.annGroupTotal = nil
	c.annColors = nil
	c.annColorVer++
	// The restriction occurrences are derived from the old record's
	// sequence: the cached placement is dropped here so the layer never
	// shows stale matches after a record change, and the version counts
	// the replacement so the «Рестриктазы» pane recomposes its per-enzyme
	// occurrence counts instead of keeping the old record's number. The
	// per-enzyme toggles are a user preference and survive the
	// replacement.
	c.restrSites = nil
	c.restrSitesR = nil
	c.restrVer++
	c.notify()
}

// naturalMode maps a record topology to the overview mode that presents it
// faithfully: circular records as rings, linear ones as lines.
func naturalMode(t dnadata.Topology) Mode {
	if t == dnadata.TopologyCircular {
		return ModeRing
	}
	return ModeLine
}

// Record returns the displayed record.
func (c *Controller) Record() *dnadata.Record { return c.rec }

// RecordInfo returns the import provenance of the displayed record: the
// detected source format and the load warnings attached to this record.
func (c *Controller) RecordInfo() RecordInfo { return c.info }

// Mode returns the current overview mode.
func (c *Controller) Mode() Mode { return c.mode }

// SetMode switches the overview mode, keeping the selection. The ring
// rotation survives the switch (see Rotation).
func (c *Controller) SetMode(m Mode) {
	if c.mode == m {
		return
	}
	c.mode = m
	c.notify()
}

// Rotation returns the display-only view angle of the ring overview, in
// radians, clockwise-positive, wrapped to [0, 2π); zero is the canonical
// orientation. It is presentation of the ring only: the linear mode ignores
// it, and the value keys the ring layout cache.
func (c *Controller) Rotation() float64 { return c.rotation }

// SetRotation turns the ring overview to rad and notifies the listeners,
// exactly like any other view change. The angle is wrapped to [0, 2π), so
// angles differing by a whole turn are the same state. The rotation is
// presentation state only: the record, the selection, the searches and the
// matching stay untouched, the linear window is unaffected, and the angle
// is preserved across mode switches and language changes. Setting the angle
// the ring already has is a no-op.
func (c *Controller) SetRotation(rad float64) {
	rad = math.Mod(rad, 2*math.Pi)
	if rad < 0 {
		rad += 2 * math.Pi
	}
	if rad == c.rotation {
		return
	}
	c.rotation = rad
	c.notify()
}

// Selected returns the selected feature ID, empty when nothing is selected.
func (c *Controller) Selected() string { return c.selected }

// Select sets the selection; an empty ID clears it. The selection survives
// mode switches and is highlighted in both the map and the details panel.
func (c *Controller) Select(id string) {
	if c.selected == id {
		return
	}
	c.selected = id
	c.notify()
}

// SelectReveal selects a feature like Select, but always notifies and
// bumps the selection version even when the feature is already selected,
// so consumers (the details panel) can scroll to it again. Tapping an
// annotation-search result uses it: every tap must re-scroll to the
// feature, even when it is already the selection.
func (c *Controller) SelectReveal(id string) {
	c.selected = id
	c.selVer++
	c.notify()
}

// SelectVersion counts selection reveals, including SelectReveal on an
// already-selected feature. A plain Select changes Selected() itself.
func (c *Controller) SelectVersion() int { return c.selVer }

// View returns the linear window.
func (c *Controller) View() mapgeom.View { return c.view }

// SetView updates the linear window.
func (c *Controller) SetView(v mapgeom.View) {
	v = v.Clamp(c.rec.Length())
	if v == c.view {
		return
	}
	c.view = v
	c.notify()
}

// SeqScalePct returns the details-panel sequence zoom in percent of the
// default column width. It is independent of the linear map window.
func (c *Controller) SeqScalePct() int { return c.seqScalePct }

// SetSeqScalePct sets the details-panel sequence zoom, clamped to
// [SeqScaleMin, SeqScaleMax]; the selection and the map window are kept.
func (c *Controller) SetSeqScalePct(pct int) {
	if pct < SeqScaleMin {
		pct = SeqScaleMin
	}
	if pct > SeqScaleMax {
		pct = SeqScaleMax
	}
	if pct == c.seqScalePct {
		return
	}
	c.seqScalePct = pct
	c.notify()
}

// ShowComplement reports whether the details panel shows the complement
// row; ShowCoords reports whether it shows coordinate labels.
func (c *Controller) ShowComplement() bool { return c.showComplement }
func (c *Controller) ShowCoords() bool     { return c.showCoords }

// SetShowComplement toggles the complement row of the details panel.
func (c *Controller) SetShowComplement(on bool) {
	if on == c.showComplement {
		return
	}
	c.showComplement = on
	c.notify()
}

// SetShowCoords toggles the coordinate labels of the details panel.
func (c *Controller) SetShowCoords(on bool) {
	if on == c.showCoords {
		return
	}
	c.showCoords = on
	c.notify()
}

// ProtThreeLetter reports whether the details panel shows the protein
// strip's letters as three-letter display codes; ProtTerminals reports
// whether the strip shows both terminal N/C markers.
func (c *Controller) ProtThreeLetter() bool { return c.protThreeLetter }
func (c *Controller) ProtTerminals() bool   { return c.protTerminals }

// SetProtThreeLetter toggles the protein strip between the one-letter and
// the three-letter display; the letters themselves (the imported text)
// are never mutated — only the presentation changes.
func (c *Controller) SetProtThreeLetter(on bool) {
	if on == c.protThreeLetter {
		return
	}
	c.protThreeLetter = on
	c.notify()
}

// SetProtTerminals toggles both terminal N/C markers of the protein strip
// with a single switch.
func (c *Controller) SetProtTerminals(on bool) {
	if on == c.protTerminals {
		return
	}
	c.protTerminals = on
	c.notify()
}

// RestrictionLabelOffset returns the extra distance, in logical pixels,
// between a restriction mark and its displayed enzyme-name label: radial
// on the ring, horizontal on the linear map. Zero is the default layout;
// it is a user preference like the other view settings and survives a
// record replacement.
func (c *Controller) RestrictionLabelOffset() int { return c.restrLabelOffset }

// SetRestrictionLabelOffset sets the mark-to-label spacing, clamped to
// [RestrictionLabelOffsetMin, RestrictionLabelOffsetMax]; the record,
// the selection and the view stay untouched. Setting the value the
// controller already has is a no-op.
func (c *Controller) SetRestrictionLabelOffset(px int) {
	if px < RestrictionLabelOffsetMin {
		px = RestrictionLabelOffsetMin
	}
	if px > RestrictionLabelOffsetMax {
		px = RestrictionLabelOffsetMax
	}
	if px == c.restrLabelOffset {
		return
	}
	c.restrLabelOffset = px
	c.notify()
}

// RestrictionTrackOffset returns the extra radial spacing, in logical
// pixels, between the restriction-mark track and the outer annotation
// tracks on the ring; the linear map ignores it. Zero is the default
// layout; like the other view settings it survives a record replacement.
func (c *Controller) RestrictionTrackOffset() int { return c.restrTrackOffset }

// SetRestrictionTrackOffset sets the ring track spacing, clamped to
// [RestrictionTrackOffsetMin, RestrictionTrackOffsetMax]; the record,
// the selection and the view stay untouched. Setting the value the
// controller already has is a no-op.
func (c *Controller) SetRestrictionTrackOffset(px int) {
	if px < RestrictionTrackOffsetMin {
		px = RestrictionTrackOffsetMin
	}
	if px > RestrictionTrackOffsetMax {
		px = RestrictionTrackOffsetMax
	}
	if px == c.restrTrackOffset {
		return
	}
	c.restrTrackOffset = px
	c.notify()
}

// Language returns the interface language of the window.
func (c *Controller) Language() Language { return c.lang }

// SetLanguage switches the interface language and notifies the listeners,
// so the content relabels its controls in place (see the translate step of
// the content listener in content.go). Nothing else about the window state
// changes: the record, the selection, the view, the settings and the search
// all survive the switch.
func (c *Controller) SetLanguage(l Language) {
	if c.lang == l {
		return
	}
	c.lang = l
	c.notify()
}

// SetWindow attaches the window the content is shown in, once after the
// window is built. The «О программе» credit dialog (about.go) parents to
// it when the final settings tab activates; no window state changes.
func (c *Controller) SetWindow(w fyne.Window) { c.win = w }

// Window returns the attached window, or nil when none is attached.
func (c *Controller) Window() fyne.Window { return c.win }

// FeatureByID looks up a feature of the record.
func (c *Controller) FeatureByID(id string) (dnadata.Feature, bool) {
	return c.rec.FeatureByID(id)
}

// RunSearch validates raw against the query alphabet (A, C, G, T, either
// case, surrounding whitespace ignored), computes the matches against the
// current record and moves the current pointer to the first match. An
// empty query after trimming clears the search. On invalid input the
// search state, the selection and the view stay untouched and the error
// is returned for the caller to display. The search topology follows the
// record, not the display mode.
func (c *Controller) RunSearch(raw string) error {
	q, err := seqsearch.Normalize(raw)
	if err != nil {
		return err
	}
	c.searchQ = q
	c.searchMatches = nil
	c.searchCur = -1
	if q != "" {
		c.searchMatches = seqsearch.Find(c.rec, q)
		if len(c.searchMatches) > 0 {
			c.searchCur = 0
			c.panToCurrentMatch()
		}
	}
	c.searchVer++
	c.notify()
	return nil
}

// SearchQuery returns the normalized active query; empty means no search.
func (c *Controller) SearchQuery() string { return c.searchQ }

// SearchMatches returns the current matches in start order; nil when no
// search is active or nothing matched.
func (c *Controller) SearchMatches() []seqsearch.Match { return c.searchMatches }

// SearchCurrent returns the match the navigation points at and whether one
// exists.
func (c *Controller) SearchCurrent() (seqsearch.Match, bool) {
	if c.searchCur < 0 || c.searchCur >= len(c.searchMatches) {
		return seqsearch.Match{}, false
	}
	return c.searchMatches[c.searchCur], true
}

// SearchPosition returns the one-based ordinal of the current match and
// the total number of matches; (0, 0) when no search is active or nothing
// matched.
func (c *Controller) SearchPosition() (cur, total int) {
	total = len(c.searchMatches)
	if c.searchCur >= 0 && c.searchCur < total {
		cur = c.searchCur + 1
	}
	return cur, total
}

// SearchVersion counts search-state changes (run, clear, navigation, record
// replacement). Consumers cache layouts against it.
func (c *Controller) SearchVersion() int { return c.searchVer }

// NextMatch advances the current pointer to the next match, wrapping from
// the last match around to the first. It is a no-op without matches.
func (c *Controller) NextMatch() { c.stepMatch(1) }

// PrevMatch moves the current pointer to the previous match, wrapping from
// the first match around to the last. It is a no-op without matches.
func (c *Controller) PrevMatch() { c.stepMatch(-1) }

func (c *Controller) stepMatch(d int) {
	if len(c.searchMatches) == 0 {
		return
	}
	n := len(c.searchMatches)
	c.searchCur = (c.searchCur + d + n) % n
	c.searchVer++
	c.panToCurrentMatch()
	c.notify()
}

// SearchHighlights builds the map highlight requests of the current search:
// one entry per match, marked when it is the current one. The highlights are
// display-only and never take part in hit testing.
func (c *Controller) SearchHighlights() []mapgeom.HighlightReq {
	if len(c.searchMatches) == 0 {
		return nil
	}
	out := make([]mapgeom.HighlightReq, 0, len(c.searchMatches))
	for i, m := range c.searchMatches {
		out = append(out, mapgeom.HighlightReq{Parts: m.Parts, Current: i == c.searchCur})
	}
	return out
}

// panToCurrentMatch keeps the current match visible in the linear overview
// via panTo.
func (c *Controller) panToCurrentMatch() {
	m, ok := c.SearchCurrent()
	if !ok {
		return
	}
	c.panTo(m.Parts[0].Start)
}

// panToRange keeps the zero-based half-open interval [start, end) visible
// in the linear overview without changing the zoom span (spec §3 jump):
//   - when the range fits inside the window, the window is moved just far
//     enough so both endpoints are visible — even when the start already
//     is and only the end lies outside;
//   - when the range is longer than the window, its start is made visible
//     by placing it at the window's left edge, so the beginning of the
//     range and as much of its body as fits stay visible; a start already
//     visible leaves the window untouched, keeping it as it is;
//   - the window is always clamped to the record.
//
// Ring mode never pans. Unlike panTo (sequence search) this never
// re-centres the window on the target.
func (c *Controller) panToRange(start, end int) {
	if c.mode != ModeLine {
		return
	}
	span := c.view.Span()
	newStart := c.view.Start
	switch {
	case end-start <= span:
		// The range fits: shift minimally so both endpoints are inside.
		if start < c.view.Start {
			newStart = start
		} else if end > c.view.End {
			newStart = end - span
		}
	default:
		// The range is longer than the window: show its start, unless it
		// is already visible.
		if start < c.view.Start || start >= c.view.End {
			newStart = start
		}
	}
	if newStart == c.view.Start {
		return
	}
	L := c.rec.Length()
	if max := L - span; newStart > max {
		newStart = max
	}
	if newStart < 0 {
		newStart = 0 // span covers the record: the full window
	}
	c.view = mapgeom.View{Start: newStart, End: newStart + span}.Clamp(L)
}

// panTo keeps the given zero-based position visible in the linear overview
// without changing the zoom span: when the position lies outside the
// window, the window is re-centered on it and clamped to the record.
// Ring mode and an already-visible position need no pan.
func (c *Controller) panTo(start int) {
	if c.mode != ModeLine {
		return
	}
	if start >= c.view.Start && start < c.view.End {
		return
	}
	span := c.view.Span()
	L := c.rec.Length()
	newStart := start - span/2
	if max := L - span; newStart > max {
		newStart = max
	}
	if newStart < 0 {
		newStart = 0 // span covers the record: the full window
	}
	c.view = mapgeom.View{Start: newStart, End: newStart + span}.Clamp(L)
}

// RunAnnotationSearch replaces the annotation-search results with every
// feature of the current record whose name or type contains the trimmed
// query as a case-insensitive substring, in record order (spec §3). An
// empty query after trimming clears the results. The search never touches
// the selection, the linear window or the sequence search.
func (c *Controller) RunAnnotationSearch(raw string) {
	q := strings.TrimSpace(raw)
	c.annQ = q
	c.annResults = matchAnnotations(c.rec, q)
	c.notify()
}

// AnnotationQuery returns the trimmed active annotation query; empty means
// no search was run.
func (c *Controller) AnnotationQuery() string { return c.annQ }

// AnnotationResults returns the features matched by the annotation search,
// in record order; nil when no search is active or nothing matched.
func (c *Controller) AnnotationResults() []dnadata.Feature { return c.annResults }

// AnnGroup is one annotation-layer group (spec §6): all features of the
// displayed record sharing the same visibility identity. Generic groups are
// derived from the record's own metadata (the imported feature type), so
// their key is a deterministic identity grounded in existing record data;
// the site group collects the explicit already-annotated site types
// (dnadata.IsSiteType) under the reserved AnnSiteGroupKey.
type AnnGroup struct {
	// Key is the deterministic group identity — the imported feature type,
	// empty for the «без типа» group, or AnnSiteGroupKey for the site
	// group. It keys the visibility state.
	Key string
	// Label is the user-readable group name: the imported feature type
	// itself, or — for the two special groups — the locale caption of the
	// controller's language (TextAnnGroupNoType for the untyped group,
	// TextAnnSiteGroup for the site group, naming the source of the layer
	// explicitly). The key is never translated.
	Label string
	// Count is the number of features in the group.
	Count int
}

// AnnSiteGroupKey is the reserved key of the site layer (spec §6): the
// single group of features whose imported type is one of the documented
// explicit GenBank site keys (dnadata.IsSiteType — «misc_binding»,
// «protein_bind»). The key carries a NUL prefix so it can never collide
// with an imported feature type; the group label (TextAnnSiteGroup, e.g.
// «Сайты (из файла)») names the file source of the layer explicitly.
const AnnSiteGroupKey = "\x00site"

// annGroupKeyOf returns the annotation-layer group key of a feature: the
// reserved site key for the explicit GenBank site types (spec §6), the
// imported feature type otherwise (the empty type being the untyped
// group, TextAnnGroupNoType). It is the single grouping rule behind
// AnnGroups, the visibility toggles and the display colours.
func annGroupKeyOf(f dnadata.Feature) string {
	if dnadata.IsSiteType(f.Type) {
		return AnnSiteGroupKey
	}
	return f.Type
}

// AnnGroups returns the annotation-layer groups of the displayed record in
// deterministic order: the site group first when the record carries site
// features, then one group per remaining imported feature type (by group
// key, the untyped group among them). A record without annotations has no
// groups; the settings area then reports the absence of imported data
// instead of toggles. Groups are display groupings only — they never change
// the record, its search results or the counts shown in «О записи»: the
// annotation search and the record info still see every annotation,
// including the site features.
func (c *Controller) AnnGroups() []AnnGroup {
	counts := make(map[string]int)
	keys := make([]string, 0, len(c.rec.Features))
	siteCount := 0
	for _, f := range c.rec.Features {
		if annGroupKeyOf(f) == AnnSiteGroupKey {
			siteCount++ // site features form the dedicated site group (spec §6)
			continue
		}
		if _, ok := counts[f.Type]; !ok {
			keys = append(keys, f.Type)
		}
		counts[f.Type]++
	}
	sort.Strings(keys)
	groups := make([]AnnGroup, 0, len(keys)+1)
	if siteCount > 0 {
		groups = append(groups, AnnGroup{Key: AnnSiteGroupKey, Label: c.lang.Text(TextAnnSiteGroup), Count: siteCount})
	}
	for _, k := range keys {
		g := AnnGroup{Key: k, Count: counts[k]}
		if k == "" {
			g.Label = c.lang.Text(TextAnnGroupNoType)
		} else {
			g.Label = k
		}
		groups = append(groups, g)
	}
	return groups
}

// AnnGroupVisible reports whether the annotation group with the given key
// is shown: a group is visible while at least one of its features is not
// hidden — the «Слои» checkbox mirrors this derived state, so a group whose
// last visible item was hidden individually turns unchecked, and showing one
// item of a fully hidden group turns it checked again without resurrecting
// the other items. Groups default to visible; unknown keys count as visible
// — the toggles only exist for groups present in the record.
func (c *Controller) AnnGroupVisible(key string) bool {
	if len(c.annHidden) == 0 {
		return true
	}
	hidden, total := c.annGroupCounts()
	tot, ok := total[key]
	if !ok {
		return true
	}
	return hidden[key] < tot
}

// SetAnnGroupVisible hides or shows an annotation group (spec §6) as a bulk
// action: off hides every feature of the group, on shows every one of them.
// Bulk on restores the whole group even when the group is already reported
// visible — the per-item «Элементы» list may have hidden individual items of
// a mixed group, and turning the group checkbox on must show all of them.
// The one state drives the ring map, the linear map and the details panel
// together — painted bands, labels, site marks, hit targets and tooltips
// filter in lockstep — and bumps AnnVersion once per effective change; a
// toggle the current hidden set already satisfies (everything of the group
// already hidden or shown) is a no-op, as is a key the record has no
// features for. The selection is never touched: a selection whose features
// are hidden stays selected and is reported by SelectedHidden.
func (c *Controller) SetAnnGroupVisible(key string, on bool) {
	if !c.hasAnnGroup(key) {
		return
	}
	var next map[string]bool
	for _, f := range c.rec.Features {
		if annGroupKeyOf(f) != key || c.annHidden[f.ID] == !on {
			continue
		}
		if next == nil {
			// Copy-on-write: the snapshot handed out for the previous
			// version stays untouched for consumers that keep it.
			next = c.cloneAnnHidden()
		}
		if on {
			delete(next, f.ID)
		} else {
			next[f.ID] = true
		}
	}
	if next == nil {
		return
	}
	c.annHidden = next
	c.annVer++
	c.notify()
}

// AnnFeatureVisible reports whether the annotation feature with the given
// stable ID is shown by the annotation-layer toggles. IDs default to
// visible — an unknown ID counts as visible, like an unknown group key;
// the per-item toggles only exist for the record's own features.
func (c *Controller) AnnFeatureVisible(id string) bool { return !c.annHidden[id] }

// SetAnnFeatureVisible hides or shows one annotation-layer entry by its
// stable feature ID: the per-item state behind the «Элементы» list. Like
// the bulk group toggles it is presentation only — the record and its
// search results are never touched — and it drives the ring map, the
// linear map and the details panel through the same hidden-ID filter, so
// hit targets and tooltips follow in lockstep. The group visibility is
// derived from it: hiding the last visible item of a group turns the group
// unchecked, showing one item of a fully hidden group turns the group
// checked again without resurrecting the other items. It bumps AnnVersion
// once per effective change; an ID the record has no feature for, or a
// toggle the current hidden set already satisfies, is a no-op. The
// selection is never touched: a hidden selection keeps its ID and is
// reported by SelectedHidden.
func (c *Controller) SetAnnFeatureVisible(id string, on bool) {
	if _, ok := c.rec.FeatureByID(id); !ok {
		return
	}
	if c.annHidden[id] == !on {
		return
	}
	next := c.cloneAnnHidden()
	if on {
		delete(next, id)
	} else {
		next[id] = true
	}
	c.annHidden = next
	c.annVer++
	c.notify()
}

// AnnEntry is one annotation-layer entry of a group for the per-item
// visibility list (the «Элементы» popup).
type AnnEntry struct {
	// ID is the stable feature ID: the identity of the entry, the key of
	// its visibility toggle and the mapping between a list row and the
	// record feature.
	ID string
	// Label is the display name the list shows: the feature's own name,
	// the feature ID when the name is empty, and — for names repeated
	// inside the group — the name plus a one-based occurrence index, so
	// every row stays distinguishable. The label is derived for display
	// only; the ID stays the row's identity.
	Label string
}

// AnnGroupEntries returns the entries of the annotation group with the
// given key in record order: the per-item rows of the «Элементы» list.
// The record has no group without features, so an unknown key (or an
// empty group) yields nil. Grouping follows the same single rule as the
// bulk toggles and the colours (annGroupKeyOf): the explicit site types
// land in the site group, every other feature in its imported type group.
func (c *Controller) AnnGroupEntries(key string) []AnnEntry {
	feats := make([]dnadata.Feature, 0, len(c.rec.Features))
	for _, f := range c.rec.Features {
		if annGroupKeyOf(f) == key {
			feats = append(feats, f)
		}
	}
	if len(feats) == 0 {
		return nil
	}
	labels := make([]string, len(feats))
	dup := make(map[string]int, len(feats))
	for i, f := range feats {
		name := strings.TrimSpace(f.Name)
		if name == "" {
			// An unnamed feature falls back to its stable ID so every
			// row carries a distinguishable caption.
			name = f.ID
		}
		labels[i] = name
		dup[name]++
	}
	repeated := false
	for _, n := range dup {
		if n > 1 {
			repeated = true
			break
		}
	}
	if repeated {
		// Names repeated inside the group get a one-based occurrence
		// index, so every duplicate row stays distinguishable.
		seen := make(map[string]int, len(feats))
		for i := range labels {
			if dup[labels[i]] > 1 {
				seen[labels[i]]++
				labels[i] = fmt.Sprintf("%s (%d)", labels[i], seen[labels[i]])
			}
		}
	}
	entries := make([]AnnEntry, len(feats))
	for i, f := range feats {
		entries[i] = AnnEntry{ID: f.ID, Label: labels[i]}
	}
	return entries
}

// cloneAnnHidden copies the hidden-ID set: every effective visibility
// change installs a new map instead of mutating the old one, so the
// snapshot a consumer holds from an earlier version never changes
// underneath it.
func (c *Controller) cloneAnnHidden() map[string]bool {
	next := make(map[string]bool, len(c.annHidden)+1)
	for id := range c.annHidden {
		next[id] = true
	}
	return next
}

// annGroupCounts returns the per-group feature counts of the current
// record — the total and the hidden number per group key — building the
// cache in one O(N) pass whenever the record or the visibility version
// changed. AnnGroupVisible reads the cache afterwards, so answering one
// group never rescans the record and no query walks the groups.
func (c *Controller) annGroupCounts() (hidden, total map[string]int) {
	if c.annGroupCacheVer == c.annVer && c.annGroupCacheRec == c.rec && c.annGroupTotal != nil {
		return c.annGroupHidden, c.annGroupTotal
	}
	total = make(map[string]int)
	hidden = make(map[string]int)
	for _, f := range c.rec.Features {
		k := annGroupKeyOf(f)
		total[k]++
		if c.annHidden[f.ID] {
			hidden[k]++
		}
	}
	c.annGroupCacheVer = c.annVer
	c.annGroupCacheRec = c.rec
	c.annGroupHidden = hidden
	c.annGroupTotal = total
	return hidden, total
}

// AnnVersion counts annotation-layer changes, including record
// replacement. Consumers cache layouts against it.
func (c *Controller) AnnVersion() int { return c.annVer }

// AnnGroupColor returns the current display colour of the annotation group
// with the given key — the colour its features paint on the ring, the
// linear overview and the details panel. Unknown keys yield the zero
// colour; the toggles and the colour squares only exist for groups the
// record actually has.
func (c *Controller) AnnGroupColor(key string) color.RGBA {
	return c.annLayerColors()[key]
}

// SetAnnGroupColor sets the display colour of one annotation group: every
// feature of the group repaints in it on the ring, the linear overview and
// the details panel — including the imported site marks — and AnnColorVersion
// bumps so every layout cache invalidates. The colour is presentation state
// only: the record and Feature.Color are never touched, the selection, the
// map viewport and the details scroll stay as they were, and nothing is
// persisted. Setting a key the record has no group for, or a colour the
// group already has, is a no-op.
func (c *Controller) SetAnnGroupColor(key string, col color.RGBA) {
	if !c.hasAnnGroup(key) {
		return
	}
	col.A = 255 // layer display colours are opaque by contract
	colors := c.annLayerColors()
	if colors[key] == col {
		return
	}
	colors[key] = col
	c.annColorVer++
	c.notify()
}

// AnnColorVersion counts annotation-layer display-colour changes, including
// record replacement. Consumers cache layouts against it, like AnnVersion
// does for visibility.
func (c *Controller) AnnColorVersion() int { return c.annColorVer }

// AnnLayerColor is the display-only colour projection of the annotation
// layers for one feature: it reports the colour of the feature's group,
// used by the map and details layouts instead of the feature's own record
// colour. The second result is false only for a feature whose group is not
// part of the layer state, which cannot happen for the record's own
// features. The record is never mutated.
func (c *Controller) AnnLayerColor(f dnadata.Feature) (color.RGBA, bool) {
	col, ok := c.annLayerColors()[annGroupKeyOf(f)]
	return col, ok
}

// annLayerColors returns the lazily computed display-colour map of the
// current record's annotation groups: the defaults of layercolors.go
// (preferred imported feature colours, deterministic collision fallback),
// overwritten by SetAnnGroupColor for the groups the user recoloured.
func (c *Controller) annLayerColors() map[string]color.RGBA {
	if c.annColors != nil {
		return c.annColors
	}
	preferred := make(map[string]color.RGBA, len(c.rec.Features))
	for _, f := range c.rec.Features {
		key := annGroupKeyOf(f)
		if _, seen := preferred[key]; seen {
			continue
		}
		if col, ok := opaqueLayerColor(f.Color); ok {
			preferred[key] = col
		}
	}
	c.annColors = assignLayerColors(c.AnnGroups(), preferred)
	return c.annColors
}

// HiddenFeatureIDs returns the feature IDs hidden by the annotation-layer
// toggles, for the layout filters of the maps and the details panel; nil
// when nothing is hidden. The returned map is the immutable snapshot of the
// current version: every effective change installs a new map instead of
// mutating this one, so a consumer that keeps the snapshot across a version
// change reads exactly the state it was built from.
func (c *Controller) HiddenFeatureIDs() map[string]bool {
	if len(c.annHidden) == 0 {
		return nil
	}
	return c.annHidden
}

// SelectedHidden reports whether the selected feature exists but its
// annotation group is hidden by a layer toggle: the selection ID is kept
// untouched, and the details-panel header reports it explicitly instead of
// drawing a highlight for a hidden layer.
func (c *Controller) SelectedHidden() bool {
	if c.selected == "" {
		return false
	}
	ids := c.HiddenFeatureIDs()
	if len(ids) == 0 {
		return false
	}
	f, ok := c.rec.FeatureByID(c.selected)
	return ok && ids[f.ID]
}

// hasAnnGroup reports whether the record has any feature of the group key:
// the site key matches the explicit site types, any other key matches the
// imported feature type itself.
func (c *Controller) hasAnnGroup(key string) bool {
	if key == AnnSiteGroupKey {
		return c.rec.HasSiteFeatures()
	}
	for _, f := range c.rec.Features {
		if f.Type == key {
			return true
		}
	}
	return false
}

// RunJump parses raw as a one-based inclusive coordinate or range and
// moves the navigation marker there (spec §3): the marker is drawn in both
// map modes and the details panel scrolls to the range start. In linear
// mode the window keeps its zoom span and is moved just far enough for the
// whole range to be visible when it fits (panToRange); a longer range
// keeps its start visible. Invalid, reversed or out-of-range input is
// rejected with a descriptive error and leaves the marker, the selection,
// the view and the sequence search untouched. An empty input after
// trimming clears the marker.
func (c *Controller) RunJump(raw string) error {
	q := strings.TrimSpace(raw)
	if q == "" {
		if _, ok := c.NavRange(); !ok {
			return nil
		}
		c.navRange = dnadata.Interval{}
		c.navVer++
		c.notify()
		return nil
	}
	iv, err := parseJumpInput(q, c.rec.Length())
	if err != nil {
		return err
	}
	c.navRange = iv
	c.navVer++
	c.panToRange(iv.Start, iv.End)
	c.notify()
	return nil
}

// NavRange returns the jumped record-space interval (zero-based, half-open)
// and whether the marker is active.
func (c *Controller) NavRange() (dnadata.Interval, bool) {
	if c.navRange.End <= c.navRange.Start {
		return dnadata.Interval{}, false
	}
	return c.navRange, true
}

// NavVersion counts navigation-marker changes, including jumps to the same
// range and record replacement. Consumers cache layouts against it.
func (c *Controller) NavVersion() int { return c.navVer }

// SetDetailsRange publishes the half-open record-space range [lo, hi) of the
// bases the details panel actually paints — the overview↔details link marker
// (first slice). Values are clamped to the record so the range can never
// outlive its record, and an empty range (hi <= lo) deactivates the marker.
// Listeners are notified only when the stored range actually changes, so a
// repaint that leaves the range untouched never feeds back into a redraw
// loop or a notify storm. The panel calls this from its generate pass with
// its rendered row bounds; the marker itself is drawn by the linear map only,
// so a change heard in ring mode would re-raster the ring for no visual
// change: there the range and version still update, but nobody is notified.
// The first linear frame after a mode switch is then already current.
func (c *Controller) SetDetailsRange(lo, hi int) {
	L := c.rec.Length()
	if lo < 0 {
		lo = 0
	}
	if lo > L {
		lo = L
	}
	if hi < lo {
		hi = lo
	}
	if hi > L {
		hi = L
	}
	next := dnadata.Interval{Start: lo, End: hi}
	if next == c.detailsRange {
		return
	}
	c.detailsRange = next
	c.detailsVer++
	if c.mode == ModeLine {
		c.notify()
	}
}

// DetailsRange returns the details-panel visible range (zero-based,
// half-open) and whether the marker is active. The range belongs to the
// displayed record: it is cleared on record replacement.
func (c *Controller) DetailsRange() (dnadata.Interval, bool) {
	if c.detailsRange.End <= c.detailsRange.Start {
		return dnadata.Interval{}, false
	}
	return c.detailsRange, true
}

// DetailsVersion counts details-range changes, including record replacement.
// Consumers cache layouts against it, like the search and navigation versions.
func (c *Controller) DetailsVersion() int { return c.detailsVer }

// NavHighlights builds the map highlight requests of the navigation
// marker: one entry with the jumped range, or nil when the marker is
// inactive. Like the search highlights it is display-only and never takes
// part in hit testing.
func (c *Controller) NavHighlights() []mapgeom.HighlightReq {
	iv, ok := c.NavRange()
	if !ok {
		return nil
	}
	return []mapgeom.HighlightReq{{Parts: []dnadata.Interval{iv}}}
}

// Complement returns the complementary strand of the record. The result is
// computed once and cached: the details panel regenerates on every state
// change and must not repeat the whole-record walk each time.
func (c *Controller) Complement() string {
	if !c.compReady {
		c.complement = dnadata.Complement(c.rec.Sequence)
		c.compReady = true
	}
	return c.complement
}

// SetFaces registers the packaged faces behind the window's layout label
// measurements; the export workflow draws with them (export.go).
func (c *Controller) SetFaces(f *maprender.Faces) { c.faces = f }

// Faces returns the registered packaged faces, or nil when the controller
// was built outside a window.
func (c *Controller) Faces() *maprender.Faces { return c.faces }

// SetDetailsPanel registers the window's details panel so the export
// workflow can draw its current fragment (export.go).
func (c *Controller) SetDetailsPanel(p *DetailsPanel) { c.panel = p }

// DetailsPanel returns the registered details panel, or nil when the
// controller was built outside a window.
func (c *Controller) DetailsPanel() *DetailsPanel { return c.panel }

// SetMapWidget registers the window's map widget so the export workflow
// can draw the very layouts the screen shows (export.go).
func (c *Controller) SetMapWidget(m *MapWidget) { c.mapw = m }

// MapWidget returns the registered map widget, or nil when the controller
// was built outside a window.
func (c *Controller) MapWidget() *MapWidget { return c.mapw }

// OnChange registers a listener notified after every state change.
func (c *Controller) OnChange(fn func()) { c.listeners = append(c.listeners, fn) }

func (c *Controller) notify() {
	for _, fn := range c.listeners {
		fn()
	}
}
