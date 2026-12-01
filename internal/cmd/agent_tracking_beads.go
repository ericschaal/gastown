package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/steveyegge/gastown/internal/beads"
)

// findCwdBeadsWorkDir finds the nearest .beads directory by walking up from CWD.
// It intentionally ignores BEADS_DIR for callers whose target is implied by
// the current rig worktree rather than inherited session environment.
func findCwdBeadsWorkDir() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}

	path := cwd
	for {
		if _, err := os.Stat(filepath.Join(path, ".beads")); err == nil {
			return path, nil
		}

		parent := filepath.Dir(path)
		if parent == path {
			break
		}
		path = parent
	}

	return "", fmt.Errorf("no .beads directory found")
}

// resolveCwdLocalBeadsDir resolves the beads database implied by the current
// directory: the nearest cwd-local .beads (following redirects) wins over an
// inherited BEADS_DIR, which remains a fallback when cwd has no .beads.
func resolveCwdLocalBeadsDir() (string, error) {
	workDir, err := findCwdBeadsWorkDir()
	if err != nil {
		workDir, err = findLocalBeadsDir()
	}
	if err != nil {
		return "", err
	}

	beadsDir := beads.ResolveBeadsDir(workDir)
	if beadsDir == "" {
		return "", fmt.Errorf("not in a beads workspace")
	}
	return beadsDir, nil
}

// resolveTownBeadsDirFromCwd returns the town beads directory for the town
// containing cwd, or "" when cwd is not inside a Gas Town workspace.
// It uses beads.FindTownRoot (outermost mayor/town.json), the same resolution
// as Beads.ForAgentBead, so a rig that carries its own mayor/town.json does
// not shadow the real town root.
func resolveTownBeadsDirFromCwd() string {
	cwd, err := os.Getwd()
	if err != nil {
		return ""
	}
	townRoot := beads.FindTownRoot(cwd)
	if townRoot == "" {
		return ""
	}
	return beads.ResolveBeadsDir(beads.GetTownBeadsPath(townRoot))
}

// resolveAgentTrackingBeadsDir resolves the beads database that holds agent
// beads (gt:agent). Agent beads live in the TOWN database regardless of the
// rig they belong to or the directory a command runs from (see
// Beads.ForAgentBead and CreateAgentBead), so agent state, await-signal and
// await-event must read and write there even when run from a rig worktree.
//
// Outside a Gas Town workspace there is no town DB, so this falls back to the
// cwd-local resolver.
func resolveAgentTrackingBeadsDir() (string, error) {
	if townBeadsDir := resolveTownBeadsDirFromCwd(); townBeadsDir != "" {
		return townBeadsDir, nil
	}
	return resolveCwdLocalBeadsDir()
}
