PlasmidViewer — macOS application bundle (CI-built release package)
===================================================================

PlasmidViewer.app is the macOS application bundle of the read-only
plasmid/linear DNA viewer (Go + Fyne). Two variants are published per
release — pick the one for your Mac:

  plasmidviewer-macos-arm64-v<version>.zip     Apple silicon (M1/M2/M3/M4)
  plasmidviewer-macos-x86_64-v<version>.zip    Intel

Verify, unpack and run:

  shasum -a 256 -c plasmidviewer-macos-<arch>-v<version>.zip.sha256
  ditto -x -k plasmidviewer-macos-<arch>-v<version>.zip .
  open PlasmidViewer.app

Bundle contents:

  Contents/Info.plist
                    bundle metadata: identifier
                    io.github.tkachukserg.plasmidviewer3, executable name,
                    version
  Contents/MacOS/plasmidviewer
                    native arm64 / x86_64 executable (cgo build)
  Contents/MacOS/restriction-enzymes.json
                    relative symlink to ../Resources/restriction-enzymes.json,
                    so the external enzyme catalog (restriction-sites layer)
                    is still found beside the executable at startup; editing
                    it and restarting applies without a rebuild. A missing or
                    invalid file disables only that layer — the rest of the
                    viewer works as usual.
  Contents/Resources/restriction-enzymes.json
                    the enzyme catalog itself — the symlink target
  Contents/Resources/LICENSE
                    MIT license for the application code
  Contents/Resources/README-MAC.txt
                    this file
  Contents/Resources/notices/
                    embedded-font license notices, verbatim:
                    LICENSE-NotoSans-OFL.txt (SIL OFL 1.1),
                    LICENSE-DejaVu.txt (Bitstream-style license). The fonts
                    themselves are embedded in the executable.

Signing status (important):

  The bundle is AD-HOC signed only (codesign --sign -). It is NOT
  Developer ID signed and NOT notarized; no Apple Developer credentials
  are used in the build. Consequences:

  - macOS Gatekeeper may object on first launch. If it does, control-click
    (right-click) the app, choose «Open» and confirm. If the system still
    blocks the app, open System Settings → Privacy & Security and use the
    «Open Anyway» control for the blocked app — that is Apple's intended
    override path. Do not disable Gatekeeper system-wide — it is not
    required for this app.

Command-line flags (same behaviour as the Linux build; launch the binary
directly instead of «open» to pass them):

  PlasmidViewer.app/Contents/MacOS/plasmidviewer
                    1280x800 window, «Ring» mode
  ... -mode line    linear mode right away
  ... -select C     with feature C selected at startup (demo record)
  ... -file /path/to/file.gb
                    GenBank/FASTA loaded at startup
  ... -help         flag help (always in English)

Not covered (not claimed): an app icon is not bundled (the app shows the
generic one), and macOS compatibility was verified on GitHub-hosted macOS
15 runners only (arm64 and x86_64); the LSMinimumSystemVersion 11.0 in
Info.plist is a declaration only — no other macOS version was tested, so
no compatibility with them is claimed.