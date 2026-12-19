# PlasmidViewer_3

**Русская версия: [README.ru.md](README.ru.md)**

PlasmidViewer_3 is a native viewer for plasmids and linear DNA maps, built
on Go + Fyne v2. The map is drawn by a custom widget (vector paths and
embedded fonts), the app works with local files and never edits anything.
The interface is bilingual: English and Russian. There is no network
access, no file modification and no telemetry — the viewer is strictly
read-only.

## Features

- Ring and linear map modes with live switching;
- opening GenBank and FASTA files, including multi-record ones, with a
  record chooser and a recent-files list;
- click-to-select features, hover tooltips, ring rotation, zoom/pan and
  keyboard navigation of the linear window;
- a sequence panel with a coordinate ruler, a complement row, annotation
  bands and a protein track for the selected CDS;
- DNA sequence search, annotation search and jump-to-coordinate;
- layers: annotations by feature type, sites declared by the file itself,
  and restriction sites from an external editable enzyme catalog;
- the Record info card («О записи…» in Russian) and the About dialog;
- exporting a view to vector SVG/PDF;
- switching the interface between English and Russian on the fly.

## Quick start

### Built-in demo record

The app starts with the built-in demo record: 5000 bp, neutral features
«Участок A»…«Участок G» (synthetic data containing no functional
elements; it includes a 1 bp feature and a join across the origin). The
window title reads «PlasmidViewer — demo record PV-1» («демо-запись PV-1»
in the Russian interface). The demo record is embedded in the program and
always available; it cannot be damaged or lost.

### Example file: Demo/pUC18.gbk

The project folder contains the example
[Demo/pUC18.gbk](Demo/pUC18.gbk) — a real GenBank file of the circular
plasmid pUC18 (2686 bp). It serves as an example for getting familiar
with map and annotation viewing.

The example can be opened in two ways:

- **through the UI**: «File → Open…» and pick the file in the dialog;
  pUC18.gbk is a single-record file, so the record chooser will not
  appear;
- **from the command line** (the same loading path as the menu):

  ```sh
  go run ./cmd/plasmidviewer -file Demo/pUC18.gbk    # from the repository root
  ./plasmidviewer -file /path/to/Demo/pUC18.gbk      # packaged binary
  ```

  Demo is not part of the package, so when running a packaged binary you
  can specify an absolute path to the file.

The difference from the built-in demo: the demo is an embedded synthetic
record, while pUC18.gbk is a real external file with real annotations.

## File formats

The «File → Open…» menu accepts the extensions `.gb`, `.gbk`, `.fa`,
`.fasta`, `.fna` (the dialog filter); any other extension is rejected with
a message listing the supported ones.

- **GenBank** (`.gb`, `.gbk`): the record name comes from the LOCUS line,
  the topology — circular/linear from LOCUS; features carry their
  location, direction (forward/reverse/unknown, including
  `complement(...)`, `join(...)`, `complement(join(...))`), partial
  boundaries `<N`/`>N` and single positions; the feature label uses the
  priority `label` → `gene` → `product` → type.
- **FASTA** (`.fa`, `.fasta`, `.fna`): records are always linear and
  without annotations; the name is the first word of the header line; the
  sequence is validated against the DNA IUPAC alphabet.
- **Multi-record files**: a numbered record chooser («1. …», «2. …»); the
  first record is selected by default, the list scrolls.
- **Parse warnings** are shown only for the selected record (record
  warnings and file-level warnings — separately); fatal errors get a
  separate dialog.
- **Open-failure diagnostics** are classified: unsupported extension,
  «file not found», «no read permission», malformed content (with the
  parser's reason). The message carries only the file name, not the
  directory path.
- Cancelling the dialog or a failed open changes nothing: the current
  record, selection, zoom and scroll stay untouched.

Parsing limitations (briefly): the GenBank parser silently strips quotes
inside qualifier values, a `=` inside qualifiers other than `/label`
truncates the value, and some malformed feature lines are skipped with a
warning. Details — in the developer reference.

The app never modifies opened files and never goes online: every
operation is local and read-only.

## Building and running

Verified on Linux (Linux Mint 22.3, Ubuntu 24.04). Requirements:

- Go ≥ 1.27.3 (the minimum is pinned by the `go` directive in `go.mod`);
- GCC and `pkg-config`;
- X11/GL headers: `libx11-dev`, `libxcursor-dev`, `libxinerama-dev`,
  `libxi-dev`, `libxrandr-dev`, `libxxf86vm-dev`, `libgl1-mesa-dev`,
  `libxkbcommon-dev`;
- Wayland headers: `libwayland-dev`;
- for the GUI — a running X11 server (`DISPLAY`).

Installing the dependencies on a Debian/Ubuntu system:

```sh
sudo apt-get install -y gcc pkg-config \
  libx11-dev libxcursor-dev libxinerama-dev libxi-dev libxrandr-dev \
  libxxf86vm-dev libgl1-mesa-dev libxkbcommon-dev libwayland-dev
```

Running from source:

```sh
go run ./cmd/plasmidviewer             # 1280×800 window, «Ring» mode
go run ./cmd/plasmidviewer -mode line  # linear mode right away
go run ./cmd/plasmidviewer -select C   # with feature C selected at startup (demo record)
go run ./cmd/plasmidviewer -file /path/to/file.gb   # GenBank/FASTA at startup
go run ./cmd/plasmidviewer -help       # flag help (always in English)
```

The `-file` flag loads a file through the same path as the «Open…» menu;
a multi-record file starts with its first record (the others stay
switchable through «File → Select record…» without re-reading the file).
A successful open, including via `-file`, lands in the recent-files list.
The `-mode`/`-select` flags are applied after the file is loaded. Flag
help and the `-file` startup diagnostics are always in English.

### Platform and package

The application is built and verified for **Linux x86-64** (baseline —
Ubuntu 24.04, glibc 2.39; the binary is dynamically linked; an X11 server
is required; the Wayland platform is compiled but was not verified at
runtime). The CI pipeline (GitHub Actions) builds the package
`plasmidviewer-linux-x86_64-<sha>.tar.gz`: the binary, `LICENSE`,
`restriction-enzymes.json`, `README-LINUX.txt`, `SHA256SUMS.txt` and the
embedded-font licenses. This is a review artifact in the Actions tab of
the workflow run (14-day retention), not a public release: CI creates no
releases and attaches nothing to tags. Other distributions and
architectures are not claimed. The archive contents and verification
steps — in [docs/README-LINUX.txt](docs/README-LINUX.txt).

A **Windows x64** release candidate is packaged by the manually
dispatched `windows-release` workflow (`.github/workflows/windows-release.yml`):
it builds `plasmidviewer-windows-x64-<sha>.zip` — a single portable
GUI-subsystem `plasmidviewer.exe` (no console on normal launch, embedded
icon/manifest/version info, system-DLL imports only) plus `LICENSE`, the
`restriction-enzymes.json` sidecar, `README-WINDOWS.txt`, the embedded-font
licenses and `SHA256SUMS.txt`, with SHA-256 manifests. CI verifies the test
gate, the PE structure and the non-GUI CLI probes; the GUI launch itself is
verified manually on a real Windows machine before any public release (the
exe is unsigned — SmartScreen may warn). Workflow details and the local
cross-build recipe — in [docs/RELEASE-WINDOWS.md](docs/RELEASE-WINDOWS.md);
package contents and quick start — in
[docs/README-WINDOWS.txt](docs/README-WINDOWS.txt).

## Interface

### Window and toolbar

The window title reads «PlasmidViewer — <record name>». The toolbar holds
the «Ring / Line» mode switch, the «−» / «+» zoom buttons for the linear
window, «Whole record» («Вся запись») to show the whole record, and «Reset
rotation» («Сбросить поворот») to zero the ring rotation angle. Below the
toolbar is the collapsible «Settings» («Настройки») area; it is collapsed
by default, so the map keeps the full height.

### Map, selection and navigation

- Clicking any visible part of a feature (arc, arrow, label, callout)
  selects the whole feature; clicking empty space deselects. The
  selection survives mode switches; the details panel scrolls to the
  selected feature by itself.
- Hovering a feature (on the map or on an annotation band) shows a
  non-interactive tooltip: the name, 1-based inclusive coordinates (all
  parts for composite features) and the strand («forward»/«reverse»/
  «not specified»).
- **Ring**: dragging with the mouse rotates the ring around its visible
  centre (ticks, features, marks and labels rotate together; the centred
  text does not). The angle is display-only: coordinate numbering, data,
  search and data export are unaffected; the tick labels stay the true
  record coordinates. Within 16 px of the centre is a dead zone. A click
  after rotation selects the feature under the cursor at its new place.
  The «Reset rotation» button returns the angle to zero (in linear mode
  it changes nothing); the angle survives mode and language switches, is
  reset when the record is replaced, and is not persisted between runs.
- **Line**: the mouse wheel zooms around the cursor, dragging pans.
  Keyboard navigation: tapping the map gives it focus (visible as an
  outline in the theme colour); «←»/«→» pan by 10% of the visible width,
  «+»/«−» zoom around the window midpoint, «Home» shows the whole record.
  The keys never intercept input in the search and jump fields.
- Above the linear map axis sits the marker band of the details panel's
  visible range: dragging the band scrolls the panel in coordinate
  space; the marker updates on scroll, zoom, resize and scale changes and
  is not drawn in ring mode. A drag started outside the band remains an
  ordinary window pan.

### Sequence panel and annotations

- Sequence rows with a ruler; with «Coordinates» on — ticks at a
  1, 2, 5 × 10ⁿ step and single-base coordinates.
- The «Sequence scale» slider (20–300%, 100% by default) changes the
  column width and the number of bases per row, independently of the
  linear-window zoom. Below 5 px columns the compact mode kicks in:
  letters are hidden, but the ruler, annotation bands, highlighting and
  scrolling remain.
- «Complement» shows/hides the complementary-strand row; «Coordinates»
  toggles the row coordinate labels.
- On scale changes and window resizes the top visible coordinate is kept:
  the topmost base acts as the viewport anchor.
- Above each row are the annotation bands: every visible interval of a
  feature is drawn as a band on a deterministic non-overlapping track
  (depending only on the record and the row). The biological end of a
  band carries an arrow; cut or joined ends carry a continuation notch.
  The feature name is drawn inside the band when it fits, otherwise it is
  carried by the tooltip. Clicking a band selects the whole feature; the
  hit-testing uses the same geometry as the rendering.
- **Protein track**: for a selected CDS the panel shows the imported
  `/translation` from the file, laid out on the codon coordinate scale.
  The toggles live in «Settings → View»: «Three-letter amino-acid codes»
  and «Terminal N/C markers». The track exists only for the selected CDS; if
  the metadata cannot anchor the text to coordinates, a short reason is
  shown instead of the track (the same reason appears in the Record info
  card).

## Search and navigation («Settings» tabs)

### «DNA search» — sequence search

The query is submitted with Enter or the «Find» button (not on every
keystroke — a dense query against a long record is not recomputed per
character). Only the letters A, C, G, T in any case are allowed; any
other character is rejected with a message and the previous result is
kept. An empty query clears the search.

The search is literal, case-insensitive, with all overlapping positions.
The topology comes from the record, not from the display mode: a circular
record allows exactly one crossing of the origin (a match may split into
two intervals), a linear one never; ambiguous bases stored in the record
never act as wildcards. «Back»/«Next» walk the matches wrapping around
both ends; the status shows the total and the current count («Matches: N
· i / N»). The linear window re-centres on the current match without
changing the zoom, and the details panel scrolls to it. The highlighting
is display-only: selection and map clicks are unaffected. Replacing the
record invalidates the old search.

### «Annotations» — annotation search

Case-insensitive substring search over the name or type of already
imported annotations; submit with Enter or «Find». The result list
scrolls; a row shows the name, 1-based inclusive coordinates (all parts
of a composite feature) and the strand, in record order. Clicking a row
selects the feature and scrolls the details panel to it. FASTA records
and the demo record have no types — the search there is by name only.
Replacing the record invalidates the old results.

### «Jump» — jump to coordinate

Accepts a coordinate `N` or an inclusive range `N–M` (hyphen, en-dash `–`
and em-dash `—` all work; spaces around the bounds are allowed). Invalid
input, an inverted range or a coordinate outside the record is rejected
with the reason. A successful jump scrolls the details panel to the start
of the range and draws a position/range marker on the map in both modes
(on the ring — a violet band just outside the outermost track; on the
line — under the axis, clipped by the visible window); the linear window
re-centres on the range. The marker is display-only; replacing the record
removes it, resizing and mode switches do not.

## Layers

### «Layers» — annotations

Already imported annotations are grouped by feature type (features
without a type form the «no type» group); the block header names the
record source («source: GenBank», «FASTA», «built-in demo record» or
«unknown»). The toggle hides and shows the group simultaneously on the
ring, the line and the details panel — hit targets and tooltips included.

- Under each toggle sits a colour swatch: it opens a compact palette
  (twelve preset colours plus the group's current colour) and recolors
  the group in all three views, site labels included.
- Next to each toggle sits a compact chip with a three-line list glyph
  (accessible name «Layer items …»): it opens a list of the group's
  features with independent visibility checkboxes; the group checkbox is
  the batch control (checked when at least one feature is visible).
- Colours are deterministic and distinct within a record: the group's own
  imported colour is preserved, collisions are resolved
  deterministically. Visibility and colours are display state: they are
  reset when the record is replaced, are not saved to disk and do not
  modify the record.
- If a feature of a hidden layer is selected, its ID is kept and the
  details-panel header adds «selection kept, but hidden».
- Layers are built only from already imported metadata: computed
  annotations (ORF, translations derived from the sequence) are not
  created.

### «Sites (from file)» — sites declared by the file

GenBank features that the file itself marks as sites — only the types
`misc_binding` (binding site) and `protein_bind` (protein-binding site),
exact case-insensitive type comparison — are shown by a separate layer as
diamonds on a dedicated track/row/band, outside the ordinary type tracks.
The layer computes nothing: only coordinates from the file, including
composite features (`join(...)`). Other keys (`misc_feature`,
`misc_signal`, `regulatory`, etc.) are not sites; the type is never
inferred from names or sequences.

One toggle in the «Annotation layers» block hides and shows the layer in
all three views; the layer colour is set by the same swatch. When several
site features overlap at one point, repeated clicks at that point walk
all candidates in file order and return to the start; the chain resets on
a point change, record change, mode change or when the cursor leaves the
map. Records without such features (FASTA, the demo record, files without
`misc_binding`/`protein_bind`) do not show the sites layer at all — this
is not confused with a hidden layer.

### «Restriction enzymes» — sites from the external catalog

The layer works from the external editable catalog
`restriction-enzymes.json`: enzyme data are data, not code; editing the
file and restarting applies the changes without a rebuild. Search order:
the directory next to the executable (the packaged binary receives the
file beside itself), then the current working directory. There is no
built-in fallback catalog: if the file is missing or fails strict
validation (schema version 1, unknown fields are an error, at most 200
enzymes, a name ≤ 64 characters unique ignoring case, a motif of only
A/C/G/T letters 1–32 long, a file ≤ 1 MiB), only this layer is disabled:
the tab shows a localized diagnostic, the tried paths are printed to
stderr, and the rest of the viewer works as before.

The shipped catalog contains 10 enzymes (EcoRI, BamHI, HindIII, PstI,
XbaI, SpeI, SalI, KpnI, SmaI, NotI; motifs verified against REBASE
identifiers through the Biopython dictionary — see
[docs/restriction-catalog.md](docs/restriction-catalog.md)).

The layer finds motif occurrences in the sequence, including the reverse-
complement orientation for non-palindromic motifs. The motif is a
recognition region, not a cut point: cut positions are not computed. A
palindromic motif gives one result per position without duplication on
the second strand; a match crossing the origin of a circular record is
one result with two parts; overlaps are shown in full; a linear record
never crosses the origin.

The controls — the «Restriction enzymes» tab: one toggle per catalog
enzyme (caption «Name (MOTIF)») and the «Show all» / «Hide all» buttons;
under an active enzyme's name — the number of its motif occurrences in
the current record. By default the layer is fully hidden. One set of
toggles drives all three views at once: diamonds with short name labels
on the ring and the linear map (the layer's own track, outside the record
tracks and the from-file sites track) and a highlight band of the matched
fragment in the details panel; the hover tooltip names the enzyme, the
1-based coordinates and the match orientation. Replacing the record
resets the found occurrences but keeps the enzyme toggles. The catalog
schema and editing rules — in
[docs/restriction-catalog.md](docs/restriction-catalog.md).

## Settings and language

The «Settings» area has eight tabs: «View», «DNA search», «Annotations»,
«Layers», «Restriction enzymes», «Jump», «Language» and «About». The tab
height is pinned: switching tabs does not shift the map and the details
panel, and heavy content scrolls inside its own tab. Collapsing,
expanding and switching tabs reset nothing: settings, queries and
results, selection, zoom, the linear overview window, layer visibility
and the selected tab all survive.

- **«View»**: the «Sequence scale» slider (20–300%), the «Complement»,
  «Coordinates», «Three-letter amino-acid codes» and «Terminal N/C
  markers» toggles, and the pixel-offset sliders «Restriction label
  offset from marks» and «Restriction track offset from arcs (ring)»
  (0 by default) — display-only spacing of the restriction layer
  geometry.
- **«Language»**: English/Русский. The app opens in English; switching
  relabels the controls, tab captions, statuses and tooltips in place,
  without recreating anything; newly opened dialogs are built already in
  the chosen language. Language is a window setting: it survives record
  replacement but is not saved between runs.

The «About» tab is a trigger: instead of a pane it opens a modal dialog
with the embedded DNA-plasmid map image, the author line (Sergey Tkachuk,
MIT License) and acknowledgements to the Fyne team and the Poly project.
The «Cancel» button («Закрыть» in Russian) closes only the dialog, not
the app.

## «File → Select record…» and recent files

- **«Select record…»** switches between the records of an already loaded
  file without re-reading it: the same chooser dialog as for opening a
  multi-record file, but pre-set to the shown record. The item is active
  only for a loaded source holding more than one record. Confirming
  commits the record through the same path as opening: selection, search,
  jump, layers and the map window reset, the mode comes from the new
  record's topology; display settings and the interface language are
  kept. Cancelling and confirming the current record are no-ops.
- **Recent files**: the «File» menu keeps at most the 8 most recently
  successfully opened local files, newest first. An entry is added only
  after the record is actually committed; failures, parse errors and
  cancels do not touch the history; switching between records of an
  already loaded file does not either. On a successful reopen the entry
  moves to the top. The labels are file names; on a name collision the
  parent directory name is added. «Clear list» empties the history. If a
  file has disappeared or moved, the «file not found» diagnostic is
  shown, and the entry stays in the list until cleared or pushed out by
  newer files.
- **Privacy**: only explicit local paths are stored — non-file URIs and
  remote authorities are rejected. The list lives in the application's
  own settings (Fyne preferences under the stable ID
  `io.github.tkachukserg.plasmidviewer3`) and never leaves the machine;
  symlinks are not resolved, so a symlinked copy is a separate entry.

## «Record info…» — the record card

The «File → Record info…» menu opens a compact read-only dialog: the
name, length, **original** topology of the record (not the display mode),
the source format and the annotation count; for the selected feature —
its type, strand and 1-based inclusive intervals (all parts of composite
features in file order), and the partial-boundary markers `<`/`>` when
present in the source. Fields absent from the source are marked as
unavailable and never invented.

- Warnings are shown in two groups with an honest scope of action:
  «Record warnings:» and «File warnings (not tied to the record):»;
  warnings of records the user did not choose are never shown.
- If the selected CDS has the `/translation` qualifier in the source, the
  card shows its text as is («imported from file»), monospaced, in a
  scrollable area, with the pinned «Copy translation» button (it copies
  exactly the qualifier text). The view never derives a translation from
  the sequence. If the text cannot be anchored to coordinates, a short
  reason is shown — the same one as on the protein track of the details
  panel. If the qualifier is absent, the status «Translation not
  specified in the file» is shown without a copy button.
- The card is modal, scrolls inside the dialog and is rebuilt from the
  current state on every open; it fits an 800×600 window.

## Export to SVG/PDF

The «File → Export…» menu opens a dialog choosing the format («PDF» or
«SVG») and what is exported — exactly four views:

- **Full circular map** — the very same layout as on screen (including
  the current rotation angle);
- **Full linear map** — the whole record, regardless of the current zoom
  window; the rest of the screen state (selection, search highlighting,
  jump markers, panel range, layers) carries over as is;
- **Sequence panel fragment** — exactly the rows the panel draws right
  now, at scale 1; if the panel has not drawn anything yet, the export
  says so and no file is saved;
- **Detailed record info (no map)** — the «Record info…» card lines plus
  the imported-translation block, word-wrapped and laid out across pages.

Then a native save dialog suggests the name
«<record name>_<ring|linear|panel|info>.<pdf|svg>». The documents are
pure vector graphics: primitives and glyph outlines of the embedded fonts
(Noto Sans, DejaVu Sans Mono — Cyrillic included), no rasters and no
external resources; PDF 1.4 flows across A4 pages, SVG is a single
standalone document. Export only reads the current state and writes the
file; cancelling and errors change nothing in the viewer.

## License

The application code is distributed under the MIT License — see
[LICENSE](LICENSE). The embedded fonts keep their own licenses (Noto
Sans — OFL, DejaVu Sans Mono — DejaVu); their license texts live in
`internal/fontres/`.

## Documentation

- Russian user-facing version: [README.ru.md](README.ru.md)
- Developer/technical reference (Russian only):
  [docs/developer-reference.ru.md](docs/developer-reference.ru.md) —
  build, format parsing, architecture, acceptance checks, limitations
- Restriction catalog — schema and editing rules:
  [docs/restriction-catalog.md](docs/restriction-catalog.md)
- Linux package contents: [docs/README-LINUX.txt](docs/README-LINUX.txt)
- Windows package contents and quick start:
  [docs/README-WINDOWS.txt](docs/README-WINDOWS.txt)
- Windows packaging workflow and candidate policy:
  [docs/RELEASE-WINDOWS.md](docs/RELEASE-WINDOWS.md)
