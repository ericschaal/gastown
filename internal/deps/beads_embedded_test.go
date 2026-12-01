package deps

import (
	"runtime/debug"
	"testing"
)

func TestEmbeddedBeadsModuleVersionFrom(t *testing.T) {
	tests := []struct {
		name string
		info *debug.BuildInfo
		want string
	}{
		{"nil info", nil, ""},
		{"module absent", &debug.BuildInfo{Deps: []*debug.Module{
			{Path: "github.com/other/mod", Version: "v2.0.0"},
		}}, ""},
		{"release version", &debug.BuildInfo{Deps: []*debug.Module{
			{Path: "github.com/other/mod", Version: "v2.0.0"},
			{Path: BeadsModulePath, Version: "v1.0.5"},
		}}, "v1.0.5"},
		{"pseudo version", &debug.BuildInfo{Deps: []*debug.Module{
			{Path: BeadsModulePath, Version: "v1.0.6-0.20261201120000-abcdef123456"},
		}}, "v1.0.6-0.20261201120000-abcdef123456"},
		{"versioned replace wins", &debug.BuildInfo{Deps: []*debug.Module{
			{Path: BeadsModulePath, Version: "v1.0.5", Replace: &debug.Module{Path: "github.com/fork/beads", Version: "v1.3.4"}},
		}}, "v1.3.4"},
		{"local dir replace falls back to required version", &debug.BuildInfo{Deps: []*debug.Module{
			{Path: BeadsModulePath, Version: "v1.0.5", Replace: &debug.Module{Path: "../beads"}},
		}}, "v1.0.5"},
		{"devel version", &debug.BuildInfo{Deps: []*debug.Module{
			{Path: BeadsModulePath, Version: "(devel)"},
		}}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := embeddedBeadsModuleVersionFrom(tt.info); got != tt.want {
				t.Errorf("embeddedBeadsModuleVersionFrom() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNormalizeModuleVersion(t *testing.T) {
	for in, want := range map[string]string{
		"v1.0.5":                               "1.0.5",
		"1.0.5":                                "1.0.5",
		"v1.0.6-0.20261201120000-abcdef123456": "1.0.6",
		"(devel)":                              "",
		"":                                     "",
	} {
		if got := NormalizeModuleVersion(in); got != want {
			t.Errorf("NormalizeModuleVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCompareBeadsSkew(t *testing.T) {
	tests := []struct {
		installed, embedded string
		want                BeadsSkew
	}{
		{"1.0.5", "1.0.5", BeadsSkewNone},
		{"1.0.9", "1.0.5", BeadsSkewNone}, // patch differences share a schema
		{"1.0.1", "1.0.5", BeadsSkewNone},
		{"1.3.4", "1.0.5", BeadsSkewBdNewer}, // the 2026-12-01 incident
		{"2.0.0", "1.9.9", BeadsSkewBdNewer},
		{"0.57.0", "1.0.5", BeadsSkewBdOlder},
		{"1.0.5", "1.1.0", BeadsSkewBdOlder},
		{"", "1.0.5", BeadsSkewNone},
		{"1.3.4", "", BeadsSkewNone},
	}
	for _, tt := range tests {
		if got := CompareBeadsSkew(tt.installed, tt.embedded); got != tt.want {
			t.Errorf("CompareBeadsSkew(%q, %q) = %d, want %d", tt.installed, tt.embedded, got, tt.want)
		}
	}
}

func TestBeadsInstallPathFor(t *testing.T) {
	if got, want := BeadsInstallPathFor("1.0.5"), "github.com/steveyegge/beads/cmd/bd@v1.0.5"; got != want {
		t.Errorf("BeadsInstallPathFor(1.0.5) = %q, want %q", got, want)
	}
	pseudo := "v1.0.6-0.20261201120000-abcdef123456"
	if got, want := BeadsInstallPathFor(pseudo), "github.com/steveyegge/beads/cmd/bd@"+pseudo; got != want {
		t.Errorf("BeadsInstallPathFor(pseudo) = %q, want %q", got, want)
	}
	if got := BeadsInstallPathFor(""); got != BeadsInstallPath {
		t.Errorf("BeadsInstallPathFor(\"\") = %q, want %q", got, BeadsInstallPath)
	}
}
