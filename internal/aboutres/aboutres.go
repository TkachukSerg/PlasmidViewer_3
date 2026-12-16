// Package aboutres embeds the static image shown in the «О программе» /
// «About» settings tab (internal/ui/about.go).
//
// The image is embedded at build time so the packaged binary renders the
// tab without any runtime working-directory dependency. The embedded copy
// is byte-identical to the user-supplied source image «DNA Plasmid Map.png»
// in the repository root (go:embed patterns cannot contain spaces, so the
// package-local copy is renamed); the source image is never modified.
package aboutres

import _ "embed"

//go:embed dna-plasmid-map.png
var dnaPlasmidMap []byte

// DNAPlasmidMapPNG returns the embedded DNA plasmid map image bytes.
func DNAPlasmidMapPNG() []byte { return dnaPlasmidMap }
