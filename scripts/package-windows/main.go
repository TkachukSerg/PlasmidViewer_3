// Command package-windows assembles the Windows x64 release-candidate
// package, the Windows counterpart of scripts/package-linux.sh:
//
//	dist/plasmidviewer-windows-x64-<short-sha>.zip
//	dist/plasmidviewer-windows-x64-<short-sha>.zip.sha256
//
// Archive members (under top dir plasmidviewer-windows-x64-<short-sha>/):
//
//	plasmidviewer.exe  GUI-subsystem PE32+ x86-64 binary (go build -trimpath,
//	                   cgo GLFW, -ldflags "-H=windowsgui" so a normal launch
//	                   opens no console window), with embedded icon, manifest
//	                   and version-info resources
//	LICENSE            root MIT license, verbatim copy
//	restriction-enzymes.json
//	                   external restriction-enzyme catalog (spec §8), read
//	                   beside the executable at startup; editing it and
//	                   restarting applies without a rebuild
//	README-WINDOWS.txt Windows runtime instructions
//	SHA256SUMS.txt     SHA-256 of every member above (verify after unpack)
//	notices/           embedded-font license notices, verbatim copies
//	                   (Noto Sans OFL, DejaVu Bitstream-style; fonts
//	                   themselves are embedded in the binary via
//	                   internal/fontres)
//
// Usage (the repository root is located by walking up from the working
// directory):
//
//	go run ./scripts/package-windows [outDir]   # default outDir: dist
//
// Requirements: go >= go.mod, git, and a Windows-x64-targeting C compiler
// for the cgo Fyne/GLFW build, passed through the environment:
//
//   - on a native Windows runner: CC=gcc with the MSYS2 UCRT64 bin
//     directory on PATH (provisioned by msys2/setup-msys2 in
//     .github/workflows/windows-release.yml; MSYS2 MINGW64 is
//     deprecated upstream);
//   - cross-compiling from Linux: CC=x86_64-w64-mingw32-gcc with the
//     mingw-w64 toolchain on PATH (see docs/RELEASE-WINDOWS.md).
//
// The exe resources (icon, manifest, version info) are generated with
// github.com/josephspurrier/goversioninfo — the same pinned tool Fyne
// itself uses for `fyne package` on Windows (v1.7.0 in fyne v2.8.4's
// go.mod) — invoked via `go run <module>@<version>` so the project's
// go.mod stays untouched. The version strings come from FyneApp.toml.
//
// Before archiving, the built PE is verified fail-closed: x86-64 machine,
// Windows GUI subsystem, a .rsrc section (the embedded resources) and
// imports restricted to Windows system DLLs. The ZIP is written with
// sorted member names and a fixed timestamp so the layout is reproducible;
// byte-for-byte reproducibility of the compiled binary is NOT claimed.
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"debug/pe"
	"encoding/binary"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// goversioninfoVersion pins the resource tool to the version Fyne v2.8.4
// itself uses for Windows packaging (fyne.io/fyne/v2 go.mod).
const goversioninfoVersion = "v1.7.0"

// systemDLLAllowlist is the complete set of DLL imports accepted in the
// packaged PE (lower-case, without path). Everything a stock Windows 10/11
// x64 install provides lives in the system directory; any other import
// (a bundled third-party DLL or a non-system runtime) fails the build —
// the package must stay a single portable executable.
var systemDLLAllowlist = map[string]bool{
	"kernel32.dll":   true,
	"kernelbase.dll": true,
	"user32.dll":     true,
	"gdi32.dll":      true,
	"gdiplus.dll":    true,
	"opengl32.dll":   true,
	"shell32.dll":    true,
	"shlwapi.dll":    true,
	"ole32.dll":      true,
	"advapi32.dll":   true,
	"ws2_32.dll":     true,
	"winmm.dll":      true,
	"dwmapi.dll":     true,
	"uxtheme.dll":    true,
	"setupapi.dll":   true,
	"cfgmgr32.dll":   true,
	"version.dll":    true,
	"msvcrt.dll":     true,
	// UCRT linkage variants. The MSYS2 UCRT64 toolchain (the CI
	// compiler) links ucrtbase.dll directly — its CRT import-library
	// inventory (mingw-w64-ucrt-x86_64-crt) contains libucrtbase.a and
	// no api-ms-win-crt libraries. UCRT toolchains that import the UCRT
	// API-set schema instead — llvm-mingw's clang, the documented local
	// cross option, verified against a real build of this app — emit the
	// api-ms-win-crt-*-l1-1-0.dll names below. Both families are
	// Windows 10+ system components (the loader resolves the API sets
	// to ucrtbase.dll). The names stay exact so the allowlist remains
	// fail-closed for anything else.
	"ucrtbase.dll":                          true,
	"api-ms-win-crt-convert-l1-1-0.dll":     true,
	"api-ms-win-crt-environment-l1-1-0.dll": true,
	"api-ms-win-crt-heap-l1-1-0.dll":        true,
	"api-ms-win-crt-locale-l1-1-0.dll":      true,
	"api-ms-win-crt-math-l1-1-0.dll":        true,
	"api-ms-win-crt-private-l1-1-0.dll":     true,
	"api-ms-win-crt-runtime-l1-1-0.dll":     true,
	"api-ms-win-crt-stdio-l1-1-0.dll":       true,
	"api-ms-win-crt-string-l1-1-0.dll":      true,
	"api-ms-win-crt-utility-l1-1-0.dll":     true,
	"bcrypt.dll":                            true,
	"ncrypt.dll":                            true,
	"secur32.dll":                           true,
	"crypt32.dll":                           true,
}

// appMeta carries the fields this tool needs from FyneApp.toml.
type appMeta struct {
	name    string
	version string
	build   int
}

func main() {
	if err := run(); err != nil {
		fail("%v", err)
	}
}

// run does the packaging work and returns errors instead of exiting, so
// deferred cleanup (temp stage dir, reserved .syso) always executes
// before the process terminates.
func run() error {
	outDir := "dist"
	switch len(os.Args) {
	case 1:
	case 2:
		outDir = os.Args[1]
	default:
		return fmt.Errorf("usage: go run ./scripts/package-windows [outDir]")
	}
	root, err := findRepoRoot()
	if err != nil {
		return err
	}

	meta, err := readFyneAppToml(filepath.Join(root, "FyneApp.toml"))
	if err != nil {
		return err
	}
	shortSHA, err := gitShortSHA(root)
	if err != nil {
		return err
	}
	name := "plasmidviewer-windows-x64-" + shortSHA

	// The cgo build needs an explicit Windows-x64-targeting C compiler;
	// check it before allocating any resources.
	if os.Getenv("CC") == "" {
		return fmt.Errorf("CC is not set: point it at a Windows-x64-targeting C compiler " +
			"(native Windows: gcc from MSYS2 UCRT64; Linux cross: x86_64-w64-mingw32-gcc)")
	}

	pkgDir := filepath.Join(root, "cmd", "plasmidviewer")
	sysoPath := filepath.Join(pkgDir, "versioninfo_windows_amd64.syso")
	// Atomically reserve the resource object path (O_CREATE|O_EXCL): a
	// pre-existing file — tracked or not — is never overwritten or
	// deleted by this tool. Only the file this run reserved is removed
	// on the way out.
	reserved, err := os.OpenFile(sysoPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("%s already exists — the packager refuses to overwrite or delete a pre-existing file; remove it manually and retry", sysoPath)
		}
		return err
	}
	if err := reserved.Close(); err != nil {
		return err
	}
	defer os.Remove(sysoPath)

	stage, err := os.MkdirTemp("", "plasmidviewer-windows-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)

	dir := filepath.Join(stage, name)
	if err := os.MkdirAll(filepath.Join(dir, "notices"), 0o755); err != nil {
		return err
	}

	// 1. Windows resources: icon, manifest, version info.
	icoPath := filepath.Join(stage, "FyneApp.ico")
	if err := writeICO(filepath.Join(root, "Icon.png"), icoPath); err != nil {
		return err
	}
	manifestPath := filepath.Join(stage, "manifest.xml")
	manifestXML, err := appManifest(meta)
	if err != nil {
		return err
	}
	if err := os.WriteFile(manifestPath, []byte(manifestXML), 0o644); err != nil {
		return err
	}
	versionInfoPath := filepath.Join(stage, "versioninfo.json")
	if err := os.WriteFile(versionInfoPath, []byte(versionInfoJSON(meta)), 0o644); err != nil {
		return err
	}
	runTool(root, "go", "run",
		"github.com/josephspurrier/goversioninfo/cmd/goversioninfo@"+goversioninfoVersion,
		"-64",
		"-icon", icoPath,
		"-manifest", manifestPath,
		"-o", sysoPath,
		versionInfoPath)

	// 2. Build the GUI-subsystem executable.
	exeOut := filepath.Join(dir, "plasmidviewer.exe")
	buildEnv := append(os.Environ(), "GOOS=windows", "GOARCH=amd64", "CGO_ENABLED=1")
	cmd := exec.Command("go", "build", "-trimpath",
		"-ldflags", "-H=windowsgui", "-o", exeOut, "./cmd/plasmidviewer")
	cmd.Dir = root
	cmd.Env = buildEnv
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("go build failed: %v\n%s", err, out)
	}

	// 3. Verify the PE before anything else consumes it.
	if err := verifyPE(exeOut); err != nil {
		return err
	}

	// 4. Copy the package members (sidecar data and notices verbatim).
	copies := []struct{ src, dst string }{
		{filepath.Join(root, "LICENSE"), filepath.Join(dir, "LICENSE")},
		{filepath.Join(root, "restriction-enzymes.json"), filepath.Join(dir, "restriction-enzymes.json")},
		{filepath.Join(root, "docs", "README-WINDOWS.txt"), filepath.Join(dir, "README-WINDOWS.txt")},
		{filepath.Join(root, "internal", "fontres", "LICENSE-NotoSans-OFL.txt"),
			filepath.Join(dir, "notices", "LICENSE-NotoSans-OFL.txt")},
		{filepath.Join(root, "internal", "fontres", "LICENSE-DejaVu.txt"),
			filepath.Join(dir, "notices", "LICENSE-DejaVu.txt")},
	}
	for _, c := range copies {
		if err := copyFile(c.src, c.dst); err != nil {
			return err
		}
	}

	// 5. Internal SHA-256 manifest (every member except itself), sorted
	// so the manifest order never depends on literal list order.
	members := []string{
		"LICENSE",
		"README-WINDOWS.txt",
		"restriction-enzymes.json",
		"notices/LICENSE-DejaVu.txt",
		"notices/LICENSE-NotoSans-OFL.txt",
		"plasmidviewer.exe",
	}
	sort.Strings(members)
	var sums bytes.Buffer
	for _, m := range members {
		h, err := sha256File(filepath.Join(dir, m))
		if err != nil {
			return err
		}
		fmt.Fprintf(&sums, "%s  %s\n", h, m)
	}
	if err := os.WriteFile(filepath.Join(dir, "SHA256SUMS.txt"), sums.Bytes(), 0o644); err != nil {
		return err
	}

	// 6. ZIP with a reproducible layout: sorted names, fixed timestamp.
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	zipPath := filepath.Join(outDir, name+".zip")
	if err := writeZip(zipPath, dir, name); err != nil {
		return err
	}

	// 7. External SHA-256 manifest for the archive itself.
	h, err := sha256File(zipPath)
	if err != nil {
		return err
	}
	if err := os.WriteFile(zipPath+".sha256", []byte(h+"  "+name+".zip\n"), 0o644); err != nil {
		return err
	}

	fmt.Println(zipPath)
	fmt.Println(zipPath + ".sha256")
	return nil
}

// findRepoRoot walks up from the working directory until it finds the
// repository markers (go.mod + FyneApp.toml + the packaged command).
func findRepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if fileExists(filepath.Join(dir, "go.mod")) &&
			fileExists(filepath.Join(dir, "FyneApp.toml")) &&
			fileExists(filepath.Join(dir, "cmd", "plasmidviewer", "main.go")) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("repository root not found above %s (run from the repository)", dir)
		}
		dir = parent
	}
}

func readFyneAppToml(path string) (appMeta, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return appMeta{}, err
	}
	m := appMeta{}
	for _, line := range strings.Split(string(data), "\n") {
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.Trim(strings.TrimSpace(val), `"`)
		switch key {
		case "Name":
			m.name = val
		case "Version":
			m.version = val
		case "Build":
			m.build, err = strconv.Atoi(val)
			if err != nil {
				return appMeta{}, fmt.Errorf("%s: invalid Build %q: %w", path, val, err)
			}
		}
	}
	if m.name == "" || m.version == "" {
		return appMeta{}, fmt.Errorf("%s: Name and Version are required", path)
	}
	return m, nil
}

func gitShortSHA(root string) (string, error) {
	cmd := exec.Command("git", "rev-parse", "--short", "HEAD")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git rev-parse --short HEAD: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// combinedAppVersion renders the four-component assembly version Windows
// side-by-side requires from the FyneApp.toml tuple, mirroring Fyne's own
// packager (cmd/fyne/internal/commands: combinedVersion): pad the version
// to at least three dot-separated parts, then append the build number
// ("1.0.0" with build 1 -> "1.0.0.1"). The result must be exactly four
// decimal components; anything else (non-numeric parts, more than three
// version parts, a negative build) would embed a manifest Windows rejects
// at launch with "side-by-side configuration is incorrect", so the
// packager fails closed instead.
func combinedAppVersion(m appMeta) (string, error) {
	parts := strings.Split(m.version, ".")
	if len(parts) > 3 {
		return "", fmt.Errorf("Version %q has more than three parts — the assembly version must be four decimal components (e.g. 1.0.0.1)", m.version)
	}
	for len(parts) < 3 {
		parts = append(parts, "0")
	}
	combined := strings.Join(parts, ".") + "." + strconv.Itoa(m.build)
	for _, part := range strings.Split(combined, ".") {
		if part == "" {
			return "", fmt.Errorf("assembly version %q from Version %q + Build %d is not four decimal components", combined, m.version, m.build)
		}
		for _, r := range part {
			if r < '0' || r > '9' {
				return "", fmt.Errorf("assembly version %q from Version %q + Build %d is not four decimal components", combined, m.version, m.build)
			}
		}
	}
	return combined, nil
}

// appManifest mirrors the minimal assembly identity Fyne's own Windows
// packager writes (cmd/fyne/internal/templates: app.manifest), which
// renders {{.CombinedVersion}} — the four-component version Windows
// side-by-side requires, not the raw FyneApp.toml Version. Emitting the
// three-part Version made packaged exes fail to launch with "side-by-side
// configuration is incorrect" (CI run 50536185892).
func appManifest(m appMeta) (string, error) {
	version, err := combinedAppVersion(m)
	if err != nil {
		return "", err
	}
	var name strings.Builder
	xml.EscapeText(&name, []byte(m.name))
	doc := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0" xmlns:asmv3="urn:schemas-microsoft-com:asm.v3">
<assemblyIdentity version="` + version + `" processorArchitecture="*" name="` + name.String() + `" type="win32"/>
</assembly>`
	// Lightweight explicit serialization check: the bytes handed to
	// goversioninfo must parse and carry exactly the computed version, so a
	// template drift fails the packager instead of shipping a manifest
	// Windows rejects at launch.
	var parsed struct {
		Identity struct {
			Version string `xml:"version,attr"`
		} `xml:"assemblyIdentity"`
	}
	if err := xml.Unmarshal([]byte(doc), &parsed); err != nil {
		return "", fmt.Errorf("generated manifest does not parse: %w", err)
	}
	if parsed.Identity.Version != version {
		return "", fmt.Errorf("generated manifest assembly version = %q, want %q", parsed.Identity.Version, version)
	}
	return doc, nil
}

// versionInfoJSON is the goversioninfo config file; the numeric version
// fields mirror FyneApp.toml (Version, Build), the strings describe the
// packaged executable.
func versionInfoJSON(m appMeta) string {
	major, minor, patch := 0, 0, 0
	fmt.Sscanf(m.version, "%d.%d.%d", &major, &minor, &patch)
	return fmt.Sprintf(`{
  "FixedFileInfo": {
    "FileVersion": {"Major": %d, "Minor": %d, "Patch": %d, "Build": %d},
    "ProductVersion": {"Major": %d, "Minor": %d, "Patch": %d, "Build": %d},
    "FileFlagsMask": "3f",
    "FileFlags": "00",
    "FileOS": "040004",
    "FileType": "01",
    "FileSubType": "00"
  },
  "StringFileInfo": {
    "Comments": "",
    "CompanyName": "",
    "FileDescription": "PlasmidViewer — read-only plasmid and linear DNA map viewer",
    "FileVersion": "%s",
    "InternalName": "plasmidviewer",
    "LegalCopyright": "",
    "LegalTrademarks": "",
    "OriginalFilename": "plasmidviewer.exe",
    "PrivateBuild": "",
    "ProductName": "%s",
    "ProductVersion": "%s",
    "SpecialBuild": ""
  },
  "VarFileInfo": {
    "Translation": {"LangID": "0409", "CharsetID": "04B0"}
  }
}
`, major, minor, patch, m.build, major, minor, patch, m.build,
		m.version, m.name, m.version)
}

// writeICO converts the PNG application icon into a single-entry ICO file
// with a PNG-compressed image — the same encoding fyne-io/image/ico.Encode
// (used by Fyne's own Windows packager) produces. Directory-entry width
// bytes hold the size modulo 256 per the ICO format (0 means 256); Windows
// decodes the embedded PNG itself, so the 512×512 source renders correctly.
func writeICO(pngPath, icoPath string) error {
	data, err := os.ReadFile(pngPath)
	if err != nil {
		return err
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("%s: %w", pngPath, err)
	}
	// Normalize into RGBA so the PNG re-encode carries the alpha channel.
	b := img.Bounds()
	rgba := image.NewRGBA(b)
	draw.Draw(rgba, b, img, b.Min, draw.Src)

	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, rgba); err != nil {
		return err
	}
	pngBytes := pngBuf.Bytes()

	dw, dh := byte(b.Dx()), byte(b.Dy())
	var out bytes.Buffer
	out.Write([]byte{
		0x00, 0x00, // reserved
		0x01, 0x00, // type: icon
		0x01, 0x00, // one image
		dw, dh, 0x00, 0x00,
		0x01, 0x00, // color planes
		0x20, 0x00, // bits per pixel
	})
	size := len(pngBytes)
	out.Write([]byte{byte(size), byte(size >> 8), byte(size >> 16), byte(size >> 24)})
	out.Write([]byte{0x16, 0x00, 0x00, 0x00}) // data offset: 6 + 16
	out.Write(pngBytes)
	return os.WriteFile(icoPath, out.Bytes(), 0o644)
}

// verifyPE fails closed unless the built executable is a Windows-x64 GUI
// image with embedded resources and system-only DLL imports.
func verifyPE(path string) error {
	f, err := pe.Open(path)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	defer f.Close()
	if f.FileHeader.Machine != pe.IMAGE_FILE_MACHINE_AMD64 {
		return fmt.Errorf("%s: PE machine 0x%04x is not x86-64", path, f.FileHeader.Machine)
	}
	oh, ok := f.OptionalHeader.(*pe.OptionalHeader64)
	if !ok {
		return fmt.Errorf("%s: no PE32+ optional header (got %T, optional header size %d)",
			path, f.OptionalHeader, f.FileHeader.SizeOfOptionalHeader)
	}
	if oh.Subsystem != 2 { // 2 = IMAGE_SUBSYSTEM_WINDOWS_GUI
		return fmt.Errorf("%s: PE subsystem is not Windows GUI (console launch would open a terminal)", path)
	}
	hasRsrc := false
	for _, s := range f.Sections {
		if strings.TrimRight(s.Name, "\x00") == ".rsrc" {
			hasRsrc = true
			break
		}
	}
	if !hasRsrc {
		return fmt.Errorf("%s: no .rsrc section — icon/manifest/version resources are missing", path)
	}
	imports, err := peImportedDLLs(path, f, oh)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if len(imports) == 0 {
		return fmt.Errorf("%s: no DLL imports found — unexpected for a cgo Fyne build", path)
	}
	for _, dll := range imports {
		if !systemDLLAllowlist[strings.ToLower(dll)] {
			return fmt.Errorf("%s: non-system DLL import %q — the package must stay self-contained", path, dll)
		}
	}
	fmt.Printf("PE verification OK: x86-64, GUI subsystem, .rsrc present, %d system DLL imports\n", len(imports))
	return nil
}

// peImportedDLLs parses the PE import directory and returns the imported
// DLL names. debug/pe's ImportedLibraries returns an empty list for
// mingw-w64-linked images, so the directory is parsed directly: the
// IMAGE_DIRECTORY_ENTRY_IMPORT data directory points at a NUL-terminated
// array of 20-byte IMAGE_IMPORT_DESCRIPTOR records whose Name field is an
// RVA to the DLL name string inside the image.
func peImportedDLLs(path string, f *pe.File, oh *pe.OptionalHeader64) ([]string, error) {
	dir := oh.DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_IMPORT]
	if dir.Size == 0 {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	rvaToOff := func(rva uint32) (int, error) {
		for _, s := range f.Sections {
			if rva >= s.VirtualAddress && rva < s.VirtualAddress+s.VirtualSize {
				off := int(s.Offset) + int(rva-s.VirtualAddress)
				if off < 0 || off > len(data) {
					return 0, fmt.Errorf("RVA %#x maps outside the file", rva)
				}
				return off, nil
			}
		}
		return 0, fmt.Errorf("RVA %#x is not inside any section", rva)
	}
	descOff, err := rvaToOff(dir.VirtualAddress)
	if err != nil {
		return nil, err
	}
	var names []string
	for i := 0; ; i++ {
		if i > 1024 {
			return nil, fmt.Errorf("import directory longer than 1024 entries — malformed image")
		}
		off := descOff + i*20 // sizeof(IMAGE_IMPORT_DESCRIPTOR)
		if off+20 > len(data) {
			return nil, fmt.Errorf("import directory runs past the end of the file")
		}
		nameRva := binary.LittleEndian.Uint32(data[off+12 : off+16])
		if nameRva == 0 {
			break // terminating zero descriptor
		}
		nameOff, err := rvaToOff(nameRva)
		if err != nil {
			return nil, err
		}
		end := bytes.IndexByte(data[nameOff:], 0)
		if end <= 0 {
			return nil, fmt.Errorf("import name at RVA %#x is not NUL-terminated inside the file", nameRva)
		}
		names = append(names, string(data[nameOff:nameOff+end]))
	}
	return names, nil
}

// writeZip archives the package dir under the top-level dir name with
// sorted entries and a fixed timestamp (the ZIP epoch floor), so
// re-running on unchanged input yields the same member layout.
func writeZip(zipPath, pkgDir, top string) error {
	var entries []string
	err := filepath.Walk(pkgDir, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || p == pkgDir {
			return nil
		}
		rel, err := filepath.Rel(pkgDir, p)
		if err != nil {
			return err
		}
		entries = append(entries, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return err
	}
	sort.Strings(entries)

	out, err := os.Create(zipPath)
	if err != nil {
		return err
	}
	defer out.Close()
	w := zip.NewWriter(out)
	defer w.Close()
	fixedTime := time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, rel := range entries {
		data, err := os.ReadFile(filepath.Join(pkgDir, filepath.FromSlash(rel)))
		if err != nil {
			return err
		}
		hdr := &zip.FileHeader{
			Name:     top + "/" + rel,
			Method:   zip.Deflate,
			Modified: fixedTime,
		}
		hdr.SetMode(0o644)
		fw, err := w.CreateHeader(hdr)
		if err != nil {
			return err
		}
		if _, err := fw.Write(data); err != nil {
			return err
		}
	}
	return w.Close()
}

func sha256File(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o644)
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// runTool executes a command in the repository root and returns a rich
// error (with the captured output) on failure.
func runTool(dir string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s %s failed: %w\n%s", name, strings.Join(args, " "), err, out)
	}
	return nil
}

// fail reports a fatal packaging error and exits non-zero. It is only
// called from main, after run's deferred cleanup has completed.
func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "package-windows: "+format+"\n", args...)
	os.Exit(1)
}
