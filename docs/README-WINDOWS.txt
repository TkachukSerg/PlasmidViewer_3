PlasmidViewer — Windows x64, portable release candidate
=======================================================

plasmidviewer.exe is the Windows x64 build of the read-only plasmid/linear
DNA viewer (Go + Fyne). It is a single portable executable: no installer,
no separate runtime to install — the binary links only against DLLs that
ship with Windows 10/11 x64.

Package contents (top-level directory plasmidviewer-windows-x64-<sha>/):

  plasmidviewer.exe
                    x64 executable, GUI subsystem (a normal double-click
                    opens no console window). Embeds the application icon,
                    a Windows manifest and file version info.
  LICENSE           MIT license of the application code
  restriction-enzymes.json
                    external restriction-enzyme catalog (recognition-sites
                    layer): read at startup beside the executable, then in
                    the current working directory; editing it and
                    restarting applies without a rebuild. If it is missing
                    or invalid, only that layer is disabled — the rest of
                    the viewer works as usual.
  README-WINDOWS.txt
                    this file
  SHA256SUMS.txt    SHA-256 of every member above
  notices/          embedded-font license notices, verbatim:
                    LICENSE-NotoSans-OFL.txt (SIL OFL 1.1),
                    LICENSE-DejaVu.txt (Bitstream-style license).
                    The fonts themselves are embedded in the executable
                    (internal/fontres).

Verify, unpack and run (PowerShell):

  # 1. check the archive against the .sha256 manifest shipped next to it
  (Get-FileHash -Algorithm SHA256 .\plasmidviewer-windows-x64-<sha>.zip).Hash `
    -eq (Get-Content .\plasmidviewer-windows-x64-<sha>.zip.sha256).Split(' ')[0]

  # 2. unpack and check every member against SHA256SUMS.txt
  Expand-Archive .\plasmidviewer-windows-x64-<sha>.zip -DestinationPath .
  cd plasmidviewer-windows-x64-<sha>
  Get-Content .\SHA256SUMS.txt | ForEach-Object {
    $hash, $name = $_ -split '\s+', 2
    if ((Get-FileHash -Algorithm SHA256 $name).Hash -ine $hash) {
      throw "checksum mismatch: $name"
    }
  }

  # 3. run
  .\plasmidviewer.exe                # 1280x800 window, «Ring» mode
  .\plasmidviewer.exe -mode line     # linear mode
  .\plasmidviewer.exe -select C      # with feature C selected at startup
  .\plasmidviewer.exe -file C:\path\to\file.gb   # GenBank/FASTA at startup

The example file Demo/pUC18.gbk from the repository can be opened through
«File → Open…» or with -file; Demo is not part of the package, so give an
absolute path when running the packaged executable.

Notes on the Windows build:

- The executable is NOT signed (no code-signing certificate is used).
  Windows SmartScreen may warn on first run; this is expected for an
  unsigned community build.
- The binary is built with the GUI subsystem, so launching it normally
  produces no console window. Command-line diagnostics (flag help,
  startup errors) are therefore not visible in a terminal; the exit codes
  still work (-help exits 0, an unknown -mode/-select exits 2).
- GUI launch is verified by a human on a real Windows machine before any
  public release; CI verifies the build, tests, packaging, PE structure
  (x64, GUI subsystem, system-only DLL imports) and the non-GUI CLI
  behavior only. See docs/RELEASE-WINDOWS.md.

Outside the verified scope (not claimed): other Windows architectures
(ARM64, 32-bit), other Windows versions than 10/11 x64, code signing and
notarization, and HiDPI behavior beyond what Fyne/GLFW provide by default.