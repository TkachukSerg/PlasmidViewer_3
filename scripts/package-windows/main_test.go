package main

import (
	"encoding/xml"
	"strings"
	"testing"
)

// TestCombinedAppVersion pins the four-component assembly version rendered
// for the Windows manifest. Windows side-by-side requires exactly four
// decimal components; Fyne's packager (cmd/fyne/internal/commands:
// combinedVersion) pads the version to at least three parts and appends
// the build number. The first row is the shipped FyneApp.toml tuple
// (Version 1.0.0, Build 1).
func TestCombinedAppVersion(t *testing.T) {
	tests := []struct {
		version string
		build   int
		want    string
	}{
		{"1.0.0", 1, "1.0.0.1"},
		{"1.2.3", 4, "1.2.3.4"},
		{"1.2", 4, "1.2.0.4"},
		{"1", 4, "1.0.0.4"},
	}
	for _, tt := range tests {
		got, err := combinedAppVersion(appMeta{name: "PlasmidViewer", version: tt.version, build: tt.build})
		if err != nil {
			t.Errorf("combinedAppVersion(%q, %d): %v", tt.version, tt.build, err)
			continue
		}
		if got != tt.want {
			t.Errorf("combinedAppVersion(%q, %d) = %q, want %q", tt.version, tt.build, got, tt.want)
		}
	}
}

// TestCombinedAppVersionRejectsInvalid pins the fail-closed behaviour:
// inputs that cannot yield four decimal components must be rejected
// instead of producing a manifest Windows rejects at launch.
func TestCombinedAppVersionRejectsInvalid(t *testing.T) {
	for _, m := range []appMeta{
		{name: "PlasmidViewer", version: "", build: 1},
		{name: "PlasmidViewer", version: "1.0.0-beta", build: 1},
		{name: "PlasmidViewer", version: "v1.0.0", build: 1},
		{name: "PlasmidViewer", version: "1.2.3.4", build: 1},
		{name: "PlasmidViewer", version: "1.0.0", build: -1},
	} {
		if got, err := combinedAppVersion(m); err == nil {
			t.Errorf("combinedAppVersion(%q, %d) = %q, want an error", m.version, m.build, got)
		}
	}
}

// TestAppManifestAssemblyVersion pins the manifest this tool embeds:
// exactly the four-component assembly version Windows side-by-side
// requires, in the identity Fyne's packager writes. This is the
// regression test for CI run 50536185892, where the raw three-part
// Version ("1.0.0") made the packaged exe fail to launch with "side-by-side
// configuration is incorrect".
func TestAppManifestAssemblyVersion(t *testing.T) {
	doc, err := appManifest(appMeta{name: "PlasmidViewer", version: "1.0.0", build: 1})
	if err != nil {
		t.Fatalf("appManifest: %v", err)
	}
	var parsed struct {
		Identity struct {
			Version string `xml:"version,attr"`
			Arch    string `xml:"processorArchitecture,attr"`
			Name    string `xml:"name,attr"`
			Type    string `xml:"type,attr"`
		} `xml:"assemblyIdentity"`
	}
	if err := xml.Unmarshal([]byte(doc), &parsed); err != nil {
		t.Fatalf("manifest does not parse: %v\n%s", err, doc)
	}
	if got := parsed.Identity.Version; got != "1.0.0.1" {
		t.Errorf("assembly version = %q, want the four-component 1.0.0.1", got)
	}
	if parts := strings.Split(parsed.Identity.Version, "."); len(parts) != 4 {
		t.Errorf("assembly version %q is not four dot-separated components", parsed.Identity.Version)
	}
	if parsed.Identity.Arch != "*" {
		t.Errorf("processorArchitecture = %q, want *", parsed.Identity.Arch)
	}
	if parsed.Identity.Name != "PlasmidViewer" {
		t.Errorf("name = %q, want PlasmidViewer", parsed.Identity.Name)
	}
	if parsed.Identity.Type != "win32" {
		t.Errorf("type = %q, want win32", parsed.Identity.Type)
	}
}

// TestAppManifestSerializedBytes pins the exact manifest serialization for
// the shipped FyneApp.toml tuple, so a template drift cannot silently
// change the embedded resource.
func TestAppManifestSerializedBytes(t *testing.T) {
	doc, err := appManifest(appMeta{name: "PlasmidViewer", version: "1.0.0", build: 1})
	if err != nil {
		t.Fatalf("appManifest: %v", err)
	}
	want := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0" xmlns:asmv3="urn:schemas-microsoft-com:asm.v3">
<assemblyIdentity version="1.0.0.1" processorArchitecture="*" name="PlasmidViewer" type="win32"/>
</assembly>`
	if doc != want {
		t.Errorf("manifest =\n%s\nwant\n%s", doc, want)
	}
}

// TestAppManifestEscapesName checks the interpolated Name is XML-escaped:
// the manifest must stay well-formed XML whatever FyneApp.toml carries.
func TestAppManifestEscapesName(t *testing.T) {
	doc, err := appManifest(appMeta{name: `A&B "X" <y>`, version: "1.0.0", build: 1})
	if err != nil {
		t.Fatalf("appManifest: %v", err)
	}
	var parsed struct {
		Identity struct {
			Name string `xml:"name,attr"`
		} `xml:"assemblyIdentity"`
	}
	if err := xml.Unmarshal([]byte(doc), &parsed); err != nil {
		t.Fatalf("escaped manifest does not parse: %v\n%s", err, doc)
	}
	if parsed.Identity.Name != `A&B "X" <y>` {
		t.Errorf("name round trip = %q, want %q", parsed.Identity.Name, `A&B "X" <y>`)
	}
	if strings.Contains(doc, "<y>") {
		t.Errorf("raw <y> must not appear in the manifest: %s", doc)
	}
}

// TestAppManifestRejectsInvalidVersion pins the fail-closed propagation:
// an unrenderable version must fail the packager instead of emitting a
// manifest Windows rejects at launch.
func TestAppManifestRejectsInvalidVersion(t *testing.T) {
	if _, err := appManifest(appMeta{name: "PlasmidViewer", version: "1.0.0-beta", build: 1}); err == nil {
		t.Error("appManifest accepted a non-four-component version, want an error")
	}
}
