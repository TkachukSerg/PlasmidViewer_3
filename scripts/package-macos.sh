#!/bin/sh
# package-macos.sh — builds the macOS application bundle for one architecture
# on a native macOS host and assembles the release package:
#   <out>/plasmidviewer-macos-<arch>-v<version>.zip
#   <out>/plasmidviewer-macos-<arch>-v<version>.zip.sha256
#
# Usage: package-macos.sh <src-dir> <out-dir> <version> <expected-arch>
#
#   src-dir       source tree to build from — the release tag/SHA checkout;
#                 ALL app code and data (binary sources, LICENSE, enzyme
#                 catalog, font notices) come from here
#   out-dir       output directory for the zip and its manifest (default dist)
#   version       bundle version, e.g. 0.2.0 (the release tag without v)
#   expected-arch arm64 or x86_64; the host architecture (uname -m) must
#                 match or the script fails closed — no cross-arch packaging
#
# The user-facing release notes (docs/README-MAC.txt) are release
# documentation and are taken from this script's own repository checkout
# (the dispatched main), not from src-dir, which is the older tag tree.
#
# Bundle layout (PlasmidViewer.app):
#   Contents/Info.plist               bundle identifier
#                                     io.github.tkachukserg.plasmidviewer3
#                                     (the same ID app.NewWithID uses in
#                                     cmd/plasmidviewer/main.go), executable
#                                     name, version, APPL package type
#   Contents/MacOS/plasmidviewer      native cgo build (go build -trimpath)
#   Contents/MacOS/restriction-enzymes.json
#                                     relative symlink ->
#                                     ../Resources/restriction-enzymes.json,
#                                     keeping the external enzyme catalog
#                                     beside the executable — the first
#                                     search path of rencat.SearchPaths
#                                     (spec §8). The symlink resolves inside
#                                     the signed bundle; the catalog data
#                                     itself must NOT sit as a plain file in
#                                     Contents/MacOS: codesign --verify
#                                     --deep --strict rejects unsigned data
#                                     files there ("code object is not
#                                     signed at all" on macOS 15).
#   Contents/Resources/restriction-enzymes.json
#                                     external enzyme catalog — the actual
#                                     static data (symlink target)
#   Contents/Resources/LICENSE        root MIT license, verbatim copy
#   Contents/Resources/README-MAC.txt install/run notes
#   Contents/Resources/notices/       embedded-font license notices, verbatim
#                                     copies (Noto Sans OFL, DejaVu
#                                     Bitstream-style; the fonts themselves
#                                     are embedded in the binary via
#                                     internal/fontres)
#
# Signing: ad-hoc only (codesign --sign -). The package is NOT Developer ID
# signed and NOT notarized — no Apple Developer credentials are used or
# required anywhere in this workflow. Gatekeeper behavior on user machines is
# documented in README-MAC.txt; nothing here disables Gatekeeper.
#
# Requirements: macOS host, Xcode command line tools (clang), go >= go.mod,
# ditto, codesign, shasum. The zip is made with ditto, which preserves the
# bundle structure, permissions and metadata.
set -eu

src=${1:?usage: package-macos.sh <src-dir> <out-dir> <version> <expected-arch>}
out_dir=${2:-dist}
version=${3:?usage: package-macos.sh <src-dir> <out-dir> <version> <expected-arch>}
expected_arch=${4:?usage: package-macos.sh <src-dir> <out-dir> <version> <expected-arch>}

repo_root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)

# Fail closed on bad inputs: unknown or mismatched architecture, unsafe
# version string, missing source tree or missing tool.
case "$expected_arch" in
  arm64|x86_64) ;;
  *) echo "unsupported architecture: $expected_arch (expected arm64 or x86_64)" >&2; exit 1 ;;
esac
host_arch=$(uname -m)
if [ "$host_arch" != "$expected_arch" ]; then
  echo "host architecture $host_arch does not match expected $expected_arch" >&2
  exit 1
fi
case "$version" in
  ''|*[!A-Za-z0-9._-]*) echo "invalid version: $version" >&2; exit 1 ;;
esac
[ -f "$src/go.mod" ] || { echo "no go.mod in source directory: $src" >&2; exit 1; }
[ -f "$src/cmd/plasmidviewer/main.go" ] || { echo "no cmd/plasmidviewer in source directory: $src" >&2; exit 1; }
[ -f "$repo_root/docs/README-MAC.txt" ] || { echo "missing release notes: $repo_root/docs/README-MAC.txt" >&2; exit 1; }
for tool in go codesign ditto shasum; do
  command -v "$tool" >/dev/null 2>&1 || { echo "missing required tool: $tool" >&2; exit 1; }
done

name="plasmidviewer-macos-$expected_arch-v$version"
app_name="PlasmidViewer.app"

stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT

mkdir -p "$stage/$app_name/Contents/MacOS" \
         "$stage/$app_name/Contents/Resources/notices"

# Native cgo build from the release-tag source tree; CGO is required for
# the GLFW/OpenGL bindings on macOS.
( cd "$src" && CGO_ENABLED=1 go build -trimpath \
    -o "$stage/$app_name/Contents/MacOS/plasmidviewer" ./cmd/plasmidviewer )

# Info.plist: the identifier matches the app ID used at runtime
# (app.NewWithID in cmd/plasmidviewer/main.go) so preferences and any
# future system integration stay tied to the same identity.
cat > "$stage/$app_name/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleName</key>
	<string>PlasmidViewer</string>
	<key>CFBundleDisplayName</key>
	<string>PlasmidViewer</string>
	<key>CFBundleExecutable</key>
	<string>plasmidviewer</string>
	<key>CFBundleIdentifier</key>
	<string>io.github.tkachukserg.plasmidviewer3</string>
	<key>CFBundleInfoDictionaryVersion</key>
	<string>6.0</string>
	<key>CFBundlePackageType</key>
	<string>APPL</string>
	<key>CFBundleShortVersionString</key>
	<string>$version</string>
	<key>CFBundleVersion</key>
	<string>$version</string>
	<key>LSMinimumSystemVersion</key>
	<string>11.0</string>
	<key>NSHighResolutionCapable</key>
	<true/>
	<key>NSHumanReadableCopyright</key>
	<string>Copyright (c) 2026 TkachukSerg. MIT License.</string>
</dict>
</plist>
EOF

# App data from the source tree (the release tag). The catalog data lives in
# Contents/Resources and only a relative symlink sits beside the executable:
# a plain unsigned data file in Contents/MacOS fails codesign --verify
# --deep --strict ("code object is not signed at all" on macOS 15). The
# symlink keeps the catalog on the first search path of rencat.SearchPaths
# and resolves inside the signed bundle, so editing it and restarting
# applies without a rebuild, exactly like the Linux package.
cp "$src/restriction-enzymes.json" \
   "$stage/$app_name/Contents/Resources/restriction-enzymes.json"
ln -s ../Resources/restriction-enzymes.json \
   "$stage/$app_name/Contents/MacOS/restriction-enzymes.json"
cp "$src/LICENSE" "$stage/$app_name/Contents/Resources/LICENSE"
cp "$src/internal/fontres/LICENSE-NotoSans-OFL.txt" \
   "$src/internal/fontres/LICENSE-DejaVu.txt" \
   "$stage/$app_name/Contents/Resources/notices/"
# Release notes from this script's own checkout (documentation, not app data).
cp "$repo_root/docs/README-MAC.txt" \
   "$stage/$app_name/Contents/Resources/README-MAC.txt"

# Ad-hoc signature (no Developer ID certificate, no notarization); verify
# it immediately so a broken signature can never reach the artifact.
codesign --force --sign - "$stage/$app_name"
codesign --verify --deep --strict --verbose=2 "$stage/$app_name"

mkdir -p "$out_dir"
out_dir=$(CDPATH= cd -- "$out_dir" && pwd)
( cd "$stage" && ditto -c -k --keepParent "$app_name" "$out_dir/$name.zip" )
( cd "$out_dir" && shasum -a 256 "$name.zip" > "$name.zip.sha256" )

# Fail closed if the zip lost the catalog symlink or its target: the lookup
# beside the executable (the first search path of rencat.SearchPaths)
# depends on both. ditto preserves the symlink in the archive.
unpack=$(mktemp -d)
trap 'rm -rf "$stage" "$unpack"' EXIT
ditto -x -k "$out_dir/$name.zip" "$unpack"
cat_link="$unpack/$app_name/Contents/MacOS/restriction-enzymes.json"
cat_file="$unpack/$app_name/Contents/Resources/restriction-enzymes.json"
if [ ! -L "$cat_link" ]; then
  echo "zip lost the catalog symlink: Contents/MacOS/restriction-enzymes.json" >&2
  exit 1
fi
if [ "$(readlink "$cat_link")" != "../Resources/restriction-enzymes.json" ]; then
  echo "catalog symlink is not the expected relative link ../Resources/restriction-enzymes.json" >&2
  exit 1
fi
if [ ! -f "$cat_file" ]; then
  echo "catalog target is missing after unpack: Contents/Resources/restriction-enzymes.json" >&2
  exit 1
fi
if ! cmp -s "$src/restriction-enzymes.json" "$cat_file"; then
  echo "catalog target differs from the source catalog after unpack" >&2
  exit 1
fi

echo "$out_dir/$name.zip"
echo "$out_dir/$name.zip.sha256"