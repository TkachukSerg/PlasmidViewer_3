# Windows release packaging (workflow)

`.github/workflows/windows-release.yml` is a manually dispatched, read-only
packaging workflow for the Windows x64 release candidate. It builds the
branch or tag selected at dispatch — resolved by GitHub to its commit SHA
(`github.sha`) — on a native GitHub-hosted Windows runner,
runs the full test gate, packages with `scripts/package-windows` and
uploads the `.zip` with its SHA-256 manifests as workflow artifacts only —
it never publishes a release, never creates or moves tags and holds no
write permissions (`contents: read`). Linux (`ci.yml` +
`scripts/package-linux.sh`) and macOS (`macos-release.yml` +
`scripts/package-macos.sh`) packaging are untouched.

## What it does

- Dispatch commit: the workflow takes no ref input. The branch or tag
  selected at dispatch resolves to a commit (`github.sha`; for a tag, the
  commit the tag points at) and the job checks out exactly that SHA — no
  ref-name matching, and it works for private repositories too.
- Toolchain: Go from `go.mod` plus a mingw-w64 **UCRT64** GCC provisioned
  explicitly by the official `msys2/setup-msys2` action, pinned to the
  `v2.35.0` release tag (verified against its action.yml, README and
  sources at that tag). `msystem: UCRT64` is set explicitly because the
  action's default is the deprecated MINGW64; `update: true` keeps the
  pacman database fresh so the package name resolves against the current
  repository — pacman then pulls the current binutils/crt/headers chain
  as dependencies of `mingw-w64-ucrt-x86_64-gcc`, robust to package
  renames. The `windows-2025` image no longer provides the MSYS2 MINGW64
  toolchain the workflow used to assume (`C:\msys64\mingw64`), and MSYS2
  itself deprecated MINGW32/MINGW64 upstream — UCRT64 is the supported
  x64 environment. The action exports `MSYSTEM` but does not add the
  toolchain to the runner `PATH`; the workflow adds
  `<msys2-location>\ucrt64\bin` from the action's `msys2-location`
  output (no hard-coded `C:\msys64`) and fails closed if `gcc.exe` is
  absent or does not run. The Fyne/GLFW build is cgo, so a
  Windows-x64-targeting GCC is mandatory; `CC=gcc` is passed to the gate
  and the packaging tool.
- Gate: `gofmt` check, `go build ./...`, `go vet ./...`,
  `go test -count=1 ./...` on the resolved commit.
- Packaging (`go run ./scripts/package-windows dist`):
  - `plasmidviewer.exe` — GUI-subsystem PE32+ x86-64
    (`-ldflags "-H=windowsgui"`, so a normal launch opens no console
    window), built with `-trimpath`;
  - exe resources (icon from `Icon.png`, minimal Fyne-style manifest,
    version info from `FyneApp.toml`) generated with
    `github.com/josephspurrier/goversioninfo` pinned to `v1.7.0` — the
    same version Fyne v2.8.4 uses for `fyne package` on Windows — invoked
    via `go run <module>@<version>` so the project `go.mod` stays
    untouched;
  - fail-closed PE verification before archiving: x86-64 machine, Windows
    GUI subsystem, `.rsrc` section present, DLL imports restricted to
    Windows system DLLs (the package stays a single portable
    executable). The allowlist covers both UCRT linkage variants:
    `ucrtbase.dll` (what the MSYS2 UCRT64 toolchain links — its CRT
    import-library inventory contains no API-set libraries) and the
    `api-ms-win-crt-*-l1-1-0.dll` API-set imports emitted by
    llvm-mingw's clang (the documented local option below). Both are
    Windows 10+ system components; a toolchain emitting any other name
    fails the gate by design;
  - the ZIP carries the top-level directory with `plasmidviewer.exe`,
    `LICENSE`, the unchanged `restriction-enzymes.json` sidecar,
    `README-WINDOWS.txt`, both embedded-font license notices and
    `SHA256SUMS.txt`; member names are sorted and timestamps fixed so the
    layout is reproducible (byte-for-byte binary reproducibility is not
    claimed);
  - external `<archive>.zip.sha256` manifest for the ZIP itself.
- Post-package verification in the workflow: external manifest check,
  unpack, member list, internal `SHA256SUMS.txt` check.
- Mandatory packaged probes (fatal on failure): `-help` exits 0 and
  `-mode bogus` exits 2 — both exit before any GLFW window code (in Fyne
  v2.8.4 `glfw.Init` runs only at window creation or `ShowAndRun`), so
  they work on the runner without a graphics session. They run via
  `Start-Process -PassThru` with a per-probe timeout and check the
  process `.ExitCode` (a GUI-subsystem exe is not waited on by the
  PowerShell call operator).
- No GUI launch attempt is made in CI: GitHub-hosted Windows runners
  provide no reliable interactive graphics session for a Fyne/GLFW
  window, so CI claims nothing about GUI launch either way. The visual
  smoke check on a real Windows machine remains mandatory.

## Candidate-only policy

The uploaded artifact is a **release candidate**, exactly like the macOS
one: a maintainer downloads it, runs the GUI check on a real Windows x64
machine (window opens, ring/line modes, open a file, restriction-enzyme
tab shows the catalog) and only then attaches it to a release manually.
The exe is unsigned — no code-signing certificate is used anywhere in this
workflow; SmartScreen warnings on first run are expected.

## Building the same package locally

From Linux (cross-compilation), with any mingw-w64 x64 toolchain on `PATH`
(e.g. the Ubuntu packages `gcc-mingw-w64-x86-64` + `mingw-w64-x86-64-dev`,
or a portable llvm-mingw):

```sh
CC=x86_64-w64-mingw32-gcc go run ./scripts/package-windows dist
```

The tool sets `GOOS=windows GOARCH=amd64 CGO_ENABLED=1` itself; it needs
`git` and the module proxy (or a warm module cache) for the pinned
goversioninfo tool. On native Windows the same command works with
`CC=gcc` from the MSYS2 UCRT64 environment (`C:\msys64\ucrt64\bin` on
`PATH`; the workflow provisions it via `msys2/setup-msys2`). The
workflow and local runs share this one tool, so artifacts cannot diverge
by packaging logic.

A UCRT-linking toolchain changes only the CRT imports: the MSYS2 UCRT64
GCC links `ucrtbase.dll`, while llvm-mingw's clang imports the
`api-ms-win-crt-*-l1-1-0.dll` API sets (both allowlisted; both are
Windows 10+ system components — the loader resolves the API sets to
`ucrtbase.dll`). A toolchain emitting any other import name fails the PE
verification by design — add the observed name to `systemDLLAllowlist`
only after verifying it is a Windows system component.

## Known limitations (not claimed)

- GUI launch unverified in CI (see above) — manual check mandatory;
- unsigned executable (SmartScreen);
- Windows 10/11 x64 only; no ARM64/32-bit builds;
- HiDPI behavior is whatever Fyne/GLFW provide without a DPI-awareness
  manifest (mirrors Fyne's own packaging default);
- runtime DLL requirements are limited to system DLLs, verified by the
  import allowlist at build time, not by launching on Windows in CI.