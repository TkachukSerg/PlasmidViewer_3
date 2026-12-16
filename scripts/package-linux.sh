#!/bin/sh
# package-linux.sh — builds the Linux x86-64 binary and assembles the CI
# review package: <out>/plasmidviewer-linux-x86_64-<short-sha>.tar.gz plus
# its SHA-256 manifest <archive>.sha256 (default out dir: dist).
#
# Archive members (under top dir plasmidviewer-linux-x86_64-<short-sha>/):
#   plasmidviewer   dynamically linked binary (go build -trimpath, cgo GLFW)
#   LICENSE         root MIT license, verbatim copy
#   restriction-enzymes.json
#                   external restriction-enzyme catalog (spec §8), read
#                   beside the binary at startup; editing it and
#                   restarting applies without a rebuild
#   README-LINUX.txt short Linux runtime instructions
#   SHA256SUMS.txt  SHA-256 of every member above (verify with sha256sum -c)
#   notices/        embedded-font license notices, verbatim copies
#                   (Noto Sans OFL, DejaVu Bitstream-style; fonts themselves
#                   are embedded in the binary via internal/fontres)
#
# Requirements: go >= go.mod, gcc + pkg-config + X11/GL/Wayland headers
# (same list as .github/workflows/ci.yml), git, GNU tar, sha256sum.
#
# Tar metadata is normalized (sorted names, fixed mtime, uid/gid 0), so the
# instructions reproduce the same archive layout; byte-for-byte reproducibility
# of the compiled binary itself is NOT verified and not claimed.
set -eu

cd "$(dirname "$0")/.."

out_dir=${1:-dist}
short_sha=$(git rev-parse --short HEAD)
name="plasmidviewer-linux-x86_64-$short_sha"

stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT

mkdir -p "$stage/$name/notices"
CGO_ENABLED=1 go build -trimpath -o "$stage/$name/plasmidviewer" ./cmd/plasmidviewer
cp LICENSE "$stage/$name/LICENSE"
cp restriction-enzymes.json "$stage/$name/restriction-enzymes.json"
cp docs/README-LINUX.txt "$stage/$name/README-LINUX.txt"
cp internal/fontres/LICENSE-NotoSans-OFL.txt \
   internal/fontres/LICENSE-DejaVu.txt \
   "$stage/$name/notices/"
(
  cd "$stage/$name"
  sha256sum plasmidviewer LICENSE restriction-enzymes.json \
    README-LINUX.txt notices/LICENSE-NotoSans-OFL.txt \
    notices/LICENSE-DejaVu.txt \
    > SHA256SUMS.txt
)

mkdir -p "$out_dir"
tar -czf "$out_dir/$name.tar.gz" \
  --format=gnu --sort=name --owner=0 --group=0 --numeric-owner \
  --mtime='UTC 1970-01-01' \
  -C "$stage" "$name"
( cd "$out_dir" && sha256sum "$name.tar.gz" > "$name.tar.gz.sha256" )

echo "$out_dir/$name.tar.gz"
echo "$out_dir/$name.tar.gz.sha256"