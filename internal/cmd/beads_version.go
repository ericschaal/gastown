// Package cmd provides CLI commands for the gt tool.
package cmd

import (
	"fmt"
	"sync"

	"github.com/steveyegge/gastown/internal/deps"
)

var (
	cachedVersionCheckResult error
	versionCheckOnce         sync.Once
)

// CheckBeadsVersion verifies that the installed beads version meets the minimum
// requirement and matches the major.minor of the beads module gt is built with.
// Returns nil if the version is fine, or an error with details if not.
// The check is performed only once per process execution.
func CheckBeadsVersion() error {
	versionCheckOnce.Do(func() {
		status, version := deps.CheckBeads()
		embedded := deps.EmbeddedBeadsVersion()
		installPath := deps.RecommendedBeadsInstallPath()
		switch status {
		case deps.BeadsOK:
			cachedVersionCheckResult = beadsSkewError(version, embedded, installPath)
		case deps.BeadsUnknown:
			cachedVersionCheckResult = fmt.Errorf("beads (bd) version could not be determined\n\nTry reinstalling: go install %s", installPath)
		case deps.BeadsNotFound:
			cachedVersionCheckResult = fmt.Errorf("beads (bd) not found in PATH\n\nInstall with: go install %s", installPath)
		case deps.BeadsTooOld:
			cachedVersionCheckResult = fmt.Errorf("beads %s is required, but %s is installed\n\nUpgrade: go install %s",
				deps.MinBeadsVersion, version, installPath)
		}
	})
	return cachedVersionCheckResult
}

// beadsSkewError returns an error when bd's major.minor differs from the
// beads module gt embeds, or nil when they match (or either is unknown).
func beadsSkewError(installed, embedded, installPath string) error {
	switch deps.CompareBeadsSkew(installed, embedded) {
	case deps.BeadsSkewBdNewer:
		return fmt.Errorf("bd %s is newer than gt's embedded beads %s; bd writes may be refused and 'bd migrate' would lock gt out\n\nInstall the matching bd: go install %s",
			installed, embedded, installPath)
	case deps.BeadsSkewBdOlder:
		return fmt.Errorf("bd %s is older than gt's embedded beads %s\n\nInstall the matching bd: go install %s",
			installed, embedded, installPath)
	}
	return nil
}
