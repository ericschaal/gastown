package doctor

import (
	"fmt"
	"os/exec"

	"github.com/steveyegge/gastown/internal/deps"
)

// BeadsBinaryCheck verifies that the beads (bd) binary is installed, meets
// the minimum version requirement, and matches the major.minor of the beads
// module gt is built with. This is an informational check with no auto-fix —
// the user must install or upgrade bd manually.
type BeadsBinaryCheck struct {
	BaseCheck

	// embeddedVersion returns the beads module version linked into gt
	// ("v1.0.5", a pseudo-version, or ""). Overridable for tests; defaults
	// to deps.EmbeddedBeadsModuleVersion.
	embeddedVersion func() string
}

// NewBeadsBinaryCheck creates a new beads binary version check.
func NewBeadsBinaryCheck() *BeadsBinaryCheck {
	return &BeadsBinaryCheck{
		BaseCheck: BaseCheck{
			CheckName:        "beads-binary",
			CheckDescription: "Check that beads (bd) is installed and matches gt's beads version",
			CheckCategory:    CategoryInfrastructure,
		},
		embeddedVersion: deps.EmbeddedBeadsModuleVersion,
	}
}

// Run checks if bd is available in PATH and reports its version status.
func (c *BeadsBinaryCheck) Run(ctx *CheckContext) *CheckResult {
	status, version := deps.CheckBeads()

	moduleVersion := ""
	if c.embeddedVersion != nil {
		moduleVersion = c.embeddedVersion()
	}
	embedded := deps.NormalizeModuleVersion(moduleVersion)
	installPath := deps.BeadsInstallPathFor(moduleVersion)

	switch status {
	case deps.BeadsOK:
		return c.checkSkew(version, embedded, installPath)

	case deps.BeadsNotFound:
		return &CheckResult{
			Name:    c.Name(),
			Status:  StatusError,
			Message: "beads (bd) not found in PATH",
			Details: []string{
				"The bd CLI is required for beads operations",
			},
			FixHint: fmt.Sprintf("Install: go install %s", installPath),
		}

	case deps.BeadsTooOld:
		return &CheckResult{
			Name:    c.Name(),
			Status:  StatusError,
			Message: fmt.Sprintf("bd %s is too old (minimum: %s)", version, deps.MinBeadsVersion),
			Details: []string{
				fmt.Sprintf("Installed version %s does not meet the minimum requirement of %s", version, deps.MinBeadsVersion),
			},
			FixHint: fmt.Sprintf("Upgrade: go install %s", installPath),
		}

	case deps.BeadsUnknown:
		return &CheckResult{
			Name:    c.Name(),
			Status:  StatusWarning,
			Message: "bd found but version could not be determined",
			FixHint: fmt.Sprintf("Try reinstalling: go install %s", installPath),
		}
	}

	return &CheckResult{
		Name:    c.Name(),
		Status:  StatusOK,
		Message: "bd available",
	}
}

// checkSkew compares a bd that meets the minimum version against the beads
// module gt embeds. A bd whose major.minor differs can run schema migrations
// gt doesn't understand, or refuse writes to a schema gt already migrated.
func (c *BeadsBinaryCheck) checkSkew(version, embedded, installPath string) *CheckResult {
	skew := deps.CompareBeadsSkew(version, embedded)
	if skew == deps.BeadsSkewNone {
		msg := fmt.Sprintf("bd %s", version)
		if embedded != "" {
			msg = fmt.Sprintf("bd %s (gt embeds beads %s)", version, embedded)
		}
		return &CheckResult{Name: c.Name(), Status: StatusOK, Message: msg}
	}

	bdPath, _ := exec.LookPath("bd")
	if bdPath == "" {
		bdPath = "bd"
	}
	details := []string{
		fmt.Sprintf("bd on PATH: %s (version %s)", bdPath, version),
		fmt.Sprintf("gt is built with beads %s (from build info)", embedded),
	}

	if skew == deps.BeadsSkewBdNewer {
		details = append(details,
			"A newer bd expects a newer database schema: it may refuse writes until the schema is migrated,",
			"and 'bd migrate' would move the schema past what gt understands, breaking mail, sling and escalate.",
			"Do NOT run 'bd migrate' to resolve this.",
		)
		return &CheckResult{
			Name:    c.Name(),
			Status:  StatusError,
			Message: fmt.Sprintf("bd %s is newer than gt's embedded beads %s (version skew)", version, embedded),
			Details: details,
			FixHint: fmt.Sprintf("Install the matching bd: go install %s", installPath),
		}
	}

	details = append(details,
		"An older bd may refuse to write to a schema that gt's beads already migrated.",
	)
	return &CheckResult{
		Name:    c.Name(),
		Status:  StatusWarning,
		Message: fmt.Sprintf("bd %s is older than gt's embedded beads %s (version skew)", version, embedded),
		Details: details,
		FixHint: fmt.Sprintf("Install the matching bd: go install %s", installPath),
	}
}
