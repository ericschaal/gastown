package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// agentTownFixture is an isolated Gas Town layout with agent beads in the
// town DB and a rig worktree whose .beads redirects to the rig DB:
//
//	<town>/mayor/town.json            town marker
//	<town>/.beads (db "hq")           agent beads live here
//	<town>/gastown/mayor/town.json    nested rig marker (live gt-gastown layout)
//	<town>/gastown/mayor/rig/.beads   rig DB "rigdb"
//	<town>/gastown/refinery/rig/.beads/redirect -> rig DB
type agentTownFixture struct {
	townRoot   string
	townBeads  string
	rigWorkDir string
	rigBeads   string
	logPath    string
}

// fakeBdScript logs every bd call and only knows the agent bead when
// BEADS_DIR is the town DB, so a lookup in any other DB fails the way the
// real bug did ("no issue found").
const fakeBdScript = `#!/bin/sh
while [ $# -gt 0 ]; do
  case "$1" in --*) shift ;; *) break ;; esac
done
cmd="$1"
case "$cmd" in
  show|update|list) ;;
  *) exit 1 ;;
esac
printf 'cmd=%s BEADS_DIR=%s DB=%s READONLY=%s AUTO=%s\n' "$cmd" "${BEADS_DIR-}" "${BEADS_DOLT_SERVER_DATABASE-}" "${BD_READONLY-}" "${BD_DOLT_AUTO_COMMIT-}" >> "$BD_LOG"
if [ "${BEADS_DIR-}" != "$FAKE_TOWN_BEADS" ]; then
  case "$cmd" in
    list) printf '[]\n'; exit 0 ;;
    *) printf 'no issue found matching %s\n' "$2" >&2; exit 1 ;;
  esac
fi
case "$cmd" in
  show)
    printf '[{"labels":["gt:agent","idle:2"]}]\n'
    ;;
  list)
    printf '[{"id":"gt-gastown-witness","title":"witness","status":"open","labels":["gt:agent"],"description":"role_type: witness\\nrig: gastown\\n"}]\n'
    ;;
esac
`

func newAgentTownFixture(t *testing.T, withTown bool) *agentTownFixture {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX shell fake bd")
	}

	// Resolve symlinks so paths match os.Getwd() (/var vs /private/var on macOS).
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("eval temp dir: %v", err)
	}
	f := &agentTownFixture{
		townRoot: filepath.Join(tmp, "gt"),
		logPath:  filepath.Join(tmp, "bd.log"),
	}
	f.townBeads = filepath.Join(f.townRoot, ".beads")
	f.rigWorkDir = filepath.Join(f.townRoot, "gastown", "refinery", "rig")
	f.rigBeads = filepath.Join(f.townRoot, "gastown", "mayor", "rig", ".beads")
	rigRedirect := filepath.Join(f.rigWorkDir, ".beads")

	for _, dir := range []string{f.townBeads, rigRedirect, f.rigBeads} {
		mustMkdir(t, dir)
	}
	if withTown {
		mustWrite(t, filepath.Join(f.townRoot, "mayor", "town.json"), `{}`)
		mustWrite(t, filepath.Join(f.townRoot, "gastown", "mayor", "town.json"), `{}`)
	}
	mustWrite(t, filepath.Join(rigRedirect, "redirect"), "../../mayor/rig/.beads")
	mustWrite(t, filepath.Join(f.townBeads, "metadata.json"),
		`{"dolt_database":"hq","dolt_server_host":"127.0.0.1","dolt_server_port":3307}`)
	mustWrite(t, filepath.Join(f.rigBeads, "metadata.json"),
		`{"dolt_database":"rigdb","dolt_server_host":"127.0.0.1","dolt_server_port":3307}`)

	binDir := filepath.Join(tmp, "bin")
	mustMkdir(t, binDir)
	if err := os.WriteFile(filepath.Join(binDir, "bd"), []byte(fakeBdScript), 0o755); err != nil {
		t.Fatalf("write fake bd: %v", err)
	}

	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("BD_LOG", f.logPath)
	t.Setenv("FAKE_TOWN_BEADS", f.townBeads)
	// Simulate a rig agent session: env points at the rig DB, never ~/gt.
	t.Setenv("GT_TOWN_ROOT", "")
	t.Setenv("GT_ROOT", "")
	t.Setenv("BEADS_DIR", f.rigBeads)
	t.Setenv("BEADS_DOLT_SERVER_DATABASE", "rigdb")
	t.Setenv("BD_READONLY", "true")
	t.Setenv("BD_DOLT_AUTO_COMMIT", "off")

	oldWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(oldWd) })
	if err := os.Chdir(f.rigWorkDir); err != nil {
		t.Fatalf("chdir rig work dir: %v", err)
	}
	return f
}

// assertAllBdCallsPinnedToTown checks that every logged show/update went to
// the town DB with the right read-only/mutation pinning.
func (f *agentTownFixture) assertAllBdCallsPinnedToTown(t *testing.T) {
	t.Helper()
	data, err := os.ReadFile(f.logPath)
	if err != nil {
		t.Fatalf("read fake bd log: %v", err)
	}
	log := strings.TrimSpace(string(data))
	if log == "" {
		t.Fatal("fake bd was not invoked")
	}
	sawUpdate := false
	for _, line := range strings.Split(log, "\n") {
		if !strings.Contains(line, "BEADS_DIR="+f.townBeads+" ") {
			t.Fatalf("bd call not pinned to town beads %q: %s\nfull log:\n%s", f.townBeads, line, log)
		}
		if !strings.Contains(line, "DB=hq ") {
			t.Fatalf("bd call not pinned to town database: %s\nfull log:\n%s", line, log)
		}
		if strings.Contains(line, "cmd=show") &&
			(!strings.Contains(line, "READONLY=true") || !strings.Contains(line, "AUTO=off")) {
			t.Fatalf("bd read was not read-only pinned: %s\nfull log:\n%s", line, log)
		}
		if strings.Contains(line, "cmd=update") {
			sawUpdate = true
			if !strings.Contains(line, "READONLY= ") || !strings.Contains(line, "AUTO=on") {
				t.Fatalf("bd mutation was not mutation pinned: %s\nfull log:\n%s", line, log)
			}
		}
	}
	if !sawUpdate {
		t.Fatalf("expected at least one bd update, log:\n%s", log)
	}
}

func mustMkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	mustMkdir(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestResolveAgentTrackingBeadsDirUsesTownFromRigCwd(t *testing.T) {
	f := newAgentTownFixture(t, true)

	got, err := resolveAgentTrackingBeadsDir()
	if err != nil {
		t.Fatalf("resolveAgentTrackingBeadsDir() error = %v", err)
	}
	if got != f.townBeads {
		t.Fatalf("resolveAgentTrackingBeadsDir() = %q, want town beads %q", got, f.townBeads)
	}

	// The cwd-local resolver still sees the rig DB (used by agents resolve).
	gotLocal, err := resolveCwdLocalBeadsDir()
	if err != nil {
		t.Fatalf("resolveCwdLocalBeadsDir() error = %v", err)
	}
	if gotLocal != f.rigBeads {
		t.Fatalf("resolveCwdLocalBeadsDir() = %q, want rig beads %q", gotLocal, f.rigBeads)
	}
}

func TestResolveAgentTrackingBeadsDirFallsBackToCwdOutsideTown(t *testing.T) {
	f := newAgentTownFixture(t, false)

	got, err := resolveAgentTrackingBeadsDir()
	if err != nil {
		t.Fatalf("resolveAgentTrackingBeadsDir() error = %v", err)
	}
	if got != f.rigBeads {
		t.Fatalf("resolveAgentTrackingBeadsDir() = %q, want cwd-local rig beads %q", got, f.rigBeads)
	}
}

func TestRunAgentStateFromRigCwdUsesTownBeads(t *testing.T) {
	f := newAgentTownFixture(t, true)

	oldSet, oldIncr, oldDel, oldJSON := agentStateSet, agentStateIncr, agentStateDel, agentStateJSON
	t.Cleanup(func() {
		agentStateSet, agentStateIncr, agentStateDel, agentStateJSON = oldSet, oldIncr, oldDel, oldJSON
	})
	agentStateSet = []string{"idle=0"}
	agentStateIncr = ""
	agentStateDel = nil
	agentStateJSON = false

	if err := runAgentState(nil, []string{"gt-gastown-witness"}); err != nil {
		t.Fatalf("runAgentState() error = %v", err)
	}
	f.assertAllBdCallsPinnedToTown(t)
}

func TestRunMoleculeAwaitSignalAgentBeadFromRigCwdUsesTownBeads(t *testing.T) {
	f := newAgentTownFixture(t, true)

	oldTimeout, oldBase, oldMult, oldMax := awaitSignalTimeout, awaitSignalBackoffBase, awaitSignalBackoffMult, awaitSignalBackoffMax
	oldQuiet, oldAgentBead, oldJSON := awaitSignalQuiet, awaitSignalAgentBead, moleculeJSON
	t.Cleanup(func() {
		awaitSignalTimeout, awaitSignalBackoffBase, awaitSignalBackoffMult, awaitSignalBackoffMax = oldTimeout, oldBase, oldMult, oldMax
		awaitSignalQuiet, awaitSignalAgentBead, moleculeJSON = oldQuiet, oldAgentBead, oldJSON
	})
	awaitSignalTimeout = "1ms"
	awaitSignalBackoffBase = ""
	awaitSignalBackoffMult = 2
	awaitSignalBackoffMax = ""
	awaitSignalQuiet = true
	awaitSignalAgentBead = "gt-gastown-witness"
	moleculeJSON = false

	if err := runMoleculeAwaitSignal(nil, nil); err != nil {
		t.Fatalf("runMoleculeAwaitSignal() error = %v", err)
	}
	f.assertAllBdCallsPinnedToTown(t)
}

func TestRunMoleculeAwaitEventAgentBeadFromRigCwdUsesTownBeads(t *testing.T) {
	f := newAgentTownFixture(t, true)

	oldChannel, oldTimeout, oldBase, oldMult, oldMax := awaitEventChannel, awaitEventTimeout, awaitEventBackoffBase, awaitEventBackoffMult, awaitEventBackoffMax
	oldQuiet, oldAgentBead, oldCleanup, oldInterval, oldJSON := awaitEventQuiet, awaitEventAgentBead, awaitEventCleanup, awaitEventContextCheckInterval, moleculeJSON
	t.Cleanup(func() {
		awaitEventChannel, awaitEventTimeout, awaitEventBackoffBase, awaitEventBackoffMult, awaitEventBackoffMax = oldChannel, oldTimeout, oldBase, oldMult, oldMax
		awaitEventQuiet, awaitEventAgentBead, awaitEventCleanup, awaitEventContextCheckInterval, moleculeJSON = oldQuiet, oldAgentBead, oldCleanup, oldInterval, oldJSON
	})
	awaitEventChannel = "refinery"
	awaitEventTimeout = "1ms"
	awaitEventBackoffBase = ""
	awaitEventBackoffMult = 2
	awaitEventBackoffMax = ""
	awaitEventQuiet = true
	awaitEventAgentBead = "gt-gastown-witness"
	awaitEventCleanup = false
	awaitEventContextCheckInterval = ""
	moleculeJSON = false

	if err := runMoleculeAwaitEvent(nil, nil); err != nil {
		t.Fatalf("runMoleculeAwaitEvent() error = %v", err)
	}
	f.assertAllBdCallsPinnedToTown(t)
}

// Regression: agents resolve --rig from a rig cwd must accept a match that
// exists only in the town DB (where agent beads live by design).
func TestRunAgentsResolveRigAcceptsTownOnlyMatch(t *testing.T) {
	newAgentTownFixture(t, true)

	oldRole, oldRig, oldJSON, oldQuiet := agentsResolveRole, agentsResolveRig, agentsResolveJSON, agentsResolveQuiet
	t.Cleanup(func() {
		agentsResolveRole, agentsResolveRig, agentsResolveJSON, agentsResolveQuiet = oldRole, oldRig, oldJSON, oldQuiet
	})
	agentsResolveRole = "witness"
	agentsResolveRig = "gastown"
	agentsResolveJSON = false
	agentsResolveQuiet = false

	var stdout, stderr bytes.Buffer
	cmd := agentsResolveCmd
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	t.Cleanup(func() {
		cmd.SetOut(nil)
		cmd.SetErr(nil)
	})

	if err := runAgentsResolve(cmd, nil); err != nil {
		t.Fatalf("runAgentsResolve() error = %v (stderr: %s)", err, stderr.String())
	}
	if got := strings.TrimSpace(stdout.String()); got != "gt-gastown-witness" {
		t.Fatalf("runAgentsResolve() printed %q, want gt-gastown-witness", got)
	}
	if stderr.Len() != 0 {
		t.Fatalf("unexpected warning for town match: %s", stderr.String())
	}
}
