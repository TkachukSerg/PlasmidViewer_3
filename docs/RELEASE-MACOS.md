# macOS release packaging (workflow)

`.github/workflows/macos-release.yml` is a manually dispatched, read-only
packaging workflow for macOS release artifacts. It builds the source of an
**existing** release tag on native GitHub-hosted Mac runners and uploads
workflow artifacts only — it never publishes a release, never creates or
moves tags, and holds no write permissions (`contents: read`). Linux
packaging (`ci.yml` + `scripts/package-linux.sh`) is untouched.

## What it does

- Input: `tag` (default `v0.2.0`). The workflow fetches the tag from the
  remote and fails closed when it is absent, malformed, or does not point
  at a commit. All application code and data are checked out from the
  resolved tag commit (`src/`); this workflow, the packaging script and
  the release notes come from the dispatched main checkout, separately.
  Go is set up from the tagged `go.mod`.
- Matrix: `macos-15` (arm64) and `macos-15-intel` (x86_64) — current
  GitHub-hosted labels; the runner architecture is asserted (`uname -m`)
  before anything is built. The macos-15 image family is scheduled for
  deprecation from August 2026; when that happens, switch both labels to
  `macos-26` / `macos-26-intel` (one-line change, nothing else).
- Per job: `go build` / `go vet` / `go test` on the tagged source, then
  `scripts/package-macos.sh` assembles `PlasmidViewer.app`:
  - `Contents/Info.plist` — identifier `io.github.tkachukserg.plasmidviewer3`
    (the same ID `app.NewWithID` uses), executable name, version from the tag;
  - the enzyme catalog: the actual file under `Contents/Resources/` with a
    relative symlink `Contents/MacOS/restriction-enzymes.json ->
    ../Resources/restriction-enzymes.json`, keeping it on the first search
    path of `rencat.SearchPaths` — editing it after install works without a
    rebuild, like the Linux package. A plain unsigned data file in
    `Contents/MacOS/` is rejected by `codesign --verify --deep --strict`
    ("code object is not signed at all" on macOS 15); a symlink that
    resolves inside the signed bundle is what ships;
  - `LICENSE`, font notices and `README-MAC.txt` under `Contents/Resources/`;
  - ad-hoc signing (`codesign --sign -`), verified immediately in the
    script, which also unpacks the finished zip and fails closed if the
    catalog symlink or its target is missing.
- CI verification: SHA-256 manifest check, unpack, single-architecture check
  (`lipo -archs`), Info.plist identifier/executable/version, bundled members,
  the catalog symlink and its target after unpack,
  `codesign --verify --deep --strict`, and mandatory packaged CLI probes run
  on the binary from the verified unpack: `-help` must exit 0 with the
  flag-package usage text, and an undefined flag must exit non-zero with the
  flag-package diagnostic. Flag parsing happens before any Fyne/GLFW/window
  code, so these probes are independent of the runner graphics session and a
  failure is fatal — the packaged binary itself is broken.
- GUI launch probe (best-effort ONLY for one known runner error): on the
  GitHub-hosted macOS 15 VMs GLFW window creation panics with the exact
  error `panic: FormatUnavailable: NSGL: Failed to find a suitable pixel
  format` — observed on both labels in run 49933040714 — because the VMs
  provide no suitable NSGL pixel format. The probe tolerates ONLY that exact
  failure and annotates the run with a warning; GUI launch is NOT claimed as
  passed in that case. Any other startup failure remains fatal. When the app
  does start, the probe verifies process startup only — not visual rendering
  or interaction.
- Artifacts (14-day retention):
  `plasmidviewer-macos-<arch>-v<version>.zip` + `.sha256`.

## Limits (documented, not worked around)

- Ad-hoc signature only: **not Developer ID signed, not notarized** (no
  Apple Developer credentials in CI). First-launch Gatekeeper behaviour is
  documented for users in `docs/README-MAC.txt`; no Gatekeeper bypass is
  performed anywhere.
- No app icon (`.icns`) is bundled; the app shows the generic icon.
- `LSMinimumSystemVersion` is set to 11.0 as a declaration only; packaging
  and verification ran on GitHub-hosted macOS 15 runners only, and no
  compatibility with other macOS versions is claimed.
- GUI launch is NOT verified on the GitHub-hosted macOS runners: GLFW window
  creation fails there with the known NSGL pixel-format error (above), and
  the best-effort probe path exists only so candidate artifacts can upload.
  The uploaded artifacts are candidates for manual verification, not
  publishable releases: a real Mac Finder/GUI check on a machine with a
  working graphics session is REQUIRED before attaching or publishing them.
  Even on a successful native start, the probe verifies process startup
  only, not GUI correctness.

## Dispatch and attach (maintainer steps, outside the workflow)

    gh workflow run macos-release.yml -R TkachukSerg/PlasmidViewer_3 -f tag=v0.2.0

Then download the artifacts and attach them to the existing v0.2.0 release
(no retag, no Linux rebuild):

    gh run download <run-id> -R TkachukSerg/PlasmidViewer_3 -D mac-dist
    gh release upload v0.2.0 mac-dist/plasmidviewer-macos-arm64-v0.2.0/plasmidviewer-macos-arm64-v0.2.0.zip* \
        mac-dist/plasmidviewer-macos-x86_64-v0.2.0/plasmidviewer-macos-x86_64-v0.2.0.zip*

The downloaded artifacts are candidates only. Before attaching or publishing
them, run the app on a real Mac with a working graphics session (Finder
double-click or `open PlasmidViewer.app`) and confirm the window appears —
CI could not verify GUI launch when the NSGL best-effort path was taken.