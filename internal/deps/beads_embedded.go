package deps

import (
	"regexp"
	"runtime/debug"
)

// BeadsModulePath is the Go module path of the beads library that gt links in.
const BeadsModulePath = "github.com/steveyegge/beads"

// beadsCmdPath is the go install path of the bd CLI, without a version suffix.
const beadsCmdPath = BeadsModulePath + "/cmd/bd"

var moduleSemverPattern = regexp.MustCompile(`^v?(\d+\.\d+\.\d+)`)

// EmbeddedBeadsVersion returns the X.Y.Z version of the beads module linked
// into the running binary, read from its build info. It returns "" when the
// binary does not link beads or carries no usable module version.
func EmbeddedBeadsVersion() string {
	return NormalizeModuleVersion(EmbeddedBeadsModuleVersion())
}

// EmbeddedBeadsModuleVersion returns the raw Go module version of the beads
// module linked into the running binary (e.g. "v1.0.5" or a pseudo-version),
// suitable for `go install ...@<version>`. Returns "" when unknown.
func EmbeddedBeadsModuleVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return embeddedBeadsModuleVersionFrom(info)
}

// embeddedBeadsModuleVersionFrom extracts the beads module version from build
// info. A versioned replace directive takes precedence; a local directory
// replace (no version) falls back to the required version.
func embeddedBeadsModuleVersionFrom(info *debug.BuildInfo) string {
	if info == nil {
		return ""
	}
	for _, dep := range info.Deps {
		if dep == nil || dep.Path != BeadsModulePath {
			continue
		}
		if dep.Replace != nil && NormalizeModuleVersion(dep.Replace.Version) != "" {
			return dep.Replace.Version
		}
		if NormalizeModuleVersion(dep.Version) != "" {
			return dep.Version
		}
		return ""
	}
	return ""
}

// NormalizeModuleVersion turns a Go module version ("v1.0.5",
// "v1.0.6-0.20261201120000-abcdef123456") into "X.Y.Z". Returns "" if the
// string does not start with a semver triple.
func NormalizeModuleVersion(version string) string {
	m := moduleSemverPattern.FindStringSubmatch(version)
	if len(m) != 2 {
		return ""
	}
	return m[1]
}

// BeadsSkew describes how the bd binary on PATH relates to the beads module
// gt was built with.
type BeadsSkew int

const (
	BeadsSkewNone    BeadsSkew = iota // same major.minor, or a version is unknown
	BeadsSkewBdNewer                  // bd major.minor is ahead of embedded beads
	BeadsSkewBdOlder                  // bd major.minor is behind embedded beads
)

// CompareBeadsSkew compares the installed bd version with the embedded beads
// version on major.minor only; patch releases share a schema. Returns
// BeadsSkewNone when either version is unknown.
//
// A bd that is newer than the embedded beads may migrate the shared Dolt
// schema past what gt understands (or refuse writes until it does); an older
// bd may refuse to write to a schema that gt's beads already migrated.
func CompareBeadsSkew(installed, embedded string) BeadsSkew {
	if installed == "" || embedded == "" {
		return BeadsSkewNone
	}
	a, b := ParseVersion(installed), ParseVersion(embedded)
	switch {
	case a[0] > b[0] || (a[0] == b[0] && a[1] > b[1]):
		return BeadsSkewBdNewer
	case a[0] < b[0] || (a[0] == b[0] && a[1] < b[1]):
		return BeadsSkewBdOlder
	}
	return BeadsSkewNone
}

// BeadsInstallPathFor returns the go install path for bd pinned to version,
// or the @latest path when version is empty. version may be a module version
// ("v1.0.5", a pseudo-version) or a bare "1.0.5".
func BeadsInstallPathFor(version string) string {
	if version == "" {
		return BeadsInstallPath
	}
	if version[0] != 'v' {
		version = "v" + version
	}
	return beadsCmdPath + "@" + version
}

// RecommendedBeadsInstallPath returns the go install path for the bd that
// matches the beads module this gt was built with, falling back to @latest
// when the embedded version is unknown.
func RecommendedBeadsInstallPath() string {
	return BeadsInstallPathFor(EmbeddedBeadsModuleVersion())
}
