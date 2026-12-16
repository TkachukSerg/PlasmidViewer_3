// Command genbigfixture writes the deterministic acceptance fixture
// (internal/bigfixture): a neutral GenBank record of 100 000 bases with
// exactly 200 annotations, used to verify that a large file opens and
// scrolls without noticeable hangs.
//
// Usage:
//
//	go run ./cmd/genbigfixture [-out path]
//
// The default output path is pv-big-100k.gb in the current directory.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/bigfixture"
)

func main() {
	out := flag.String("out", "pv-big-100k.gb", "path of the generated GenBank fixture")
	flag.Parse()
	if err := os.WriteFile(*out, []byte(bigfixture.GenBank()), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	fmt.Printf("wrote %s (%d bases, %d annotations)\n", *out, bigfixture.Length, bigfixture.FeatureCount)
}
