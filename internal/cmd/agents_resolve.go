package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"github.com/steveyegge/gastown/internal/beads"
)

var (
	agentsResolveRole  string
	agentsResolveRig   string
	agentsResolveJSON  bool
	agentsResolveQuiet bool
)

var agentsResolveCmd = &cobra.Command{
	Use:   "resolve",
	Short: "Resolve the active agent bead for a role",
	Long: `Resolve the active agent bead for a role.

The resolver searches the town database and the current rig database across
both durable issues and ephemeral wisps. Agent beads live in the town database
by design, so it prefers the town wisp record, then town issue, rig wisp, and
rig issue. Closed beads are ignored.

A match found only in the rig database is a legacy rig-local agent bead. It is
still returned, with a warning on stderr, because gt agents state and the
await-signal/await-event --agent-bead paths operate on the town database.`,
	RunE: runAgentsResolve,
}

func init() {
	agentsResolveCmd.Flags().StringVar(&agentsResolveRole, "role", "", "Agent role to resolve (witness, refinery, crew, polecat, mayor, deacon)")
	agentsResolveCmd.Flags().StringVar(&agentsResolveRig, "rig", "", "Rig name for rig-scoped roles")
	agentsResolveCmd.Flags().BoolVar(&agentsResolveJSON, "json", false, "Output match provenance as JSON")
	agentsResolveCmd.Flags().BoolVar(&agentsResolveQuiet, "quiet", false, "Suppress no-match diagnostics")
	agentsCmd.AddCommand(agentsResolveCmd)
}

type agentBeadSource string

const (
	agentSourceRigWisps   agentBeadSource = "rig-wisps"
	agentSourceRigIssues  agentBeadSource = "rig-issues"
	agentSourceTownWisps  agentBeadSource = "town-wisps"
	agentSourceTownIssues agentBeadSource = "town-issues"
)

type agentBeadCandidate struct {
	ID       string
	Source   agentBeadSource
	BeadsDir string
	Status   string
	Issue    *beads.Issue
}

type agentsResolveResult struct {
	ID       string `json:"id"`
	Source   string `json:"source"`
	BeadsDir string `json:"beads_dir"`
	Status   string `json:"status"`
}

func runAgentsResolve(cmd *cobra.Command, _ []string) error {
	role := strings.TrimSpace(agentsResolveRole)
	rig := strings.TrimSpace(agentsResolveRig)
	if role == "" {
		return fmt.Errorf("--role is required")
	}

	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("getting working directory: %w", err)
	}
	// The cwd-local DB is optional: from the town root, or anywhere the town
	// DB is reachable, the town candidates alone are enough.
	inTown := beads.FindTownRoot(cwd) != ""
	currentBeadsDir, cwdErr := resolveCwdLocalBeadsDir()
	if cwdErr != nil && !inTown {
		return cwdErr
	}

	candidates, err := findAgentBeadCandidates(cwd, currentBeadsDir)
	if err != nil {
		return err
	}

	var matches []agentBeadCandidate
	for _, candidate := range candidates {
		if agentBeadMatches(candidate.Issue, role, rig) {
			matches = append(matches, candidate)
		}
	}

	match, err := pickBestAgentBead(matches)
	if err != nil {
		return err
	}
	if match == nil {
		message := fmt.Sprintf("no agent bead found for role %q", role)
		if rig != "" {
			message += fmt.Sprintf(" in rig %q", rig)
		}
		if agentsResolveJSON {
			_ = json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]string{"error": message})
			return NewSilentExit(1)
		}
		if agentsResolveQuiet {
			return NewSilentExit(1)
		}
		return fmt.Errorf("%s", message)
	}
	if inTown && !agentBeadSourceIsTown(match.Source) && !agentsResolveQuiet && !agentsResolveJSON {
		fmt.Fprintf(cmd.ErrOrStderr(), "warning: agent bead %s was found only in %s (%s); agent beads belong in the town database, and gt agents state / await --agent-bead will not see it\n",
			match.ID, match.Source, match.BeadsDir)
	}

	if agentsResolveJSON {
		return json.NewEncoder(cmd.OutOrStdout()).Encode(agentsResolveResult{
			ID:       match.ID,
			Source:   string(match.Source),
			BeadsDir: match.BeadsDir,
			Status:   match.Status,
		})
	}

	fmt.Fprintln(cmd.OutOrStdout(), match.ID)
	return nil
}

// findAgentBeadCandidates loads agent beads from the town database (the
// canonical home of agent beads) and, when cwd resolves to a different
// database, from that rig database as well. currentBeadsDir may be empty.
// When cwd is the town itself, its beads are labelled as town sources.
func findAgentBeadCandidates(cwd, currentBeadsDir string) ([]agentBeadCandidate, error) {
	var candidates []agentBeadCandidate

	townBeadsDir := ""
	if townRoot := beads.FindTownRoot(cwd); townRoot != "" {
		townBeadsDir = beads.ResolveBeadsDir(beads.GetTownBeadsPath(townRoot))
	}

	if townBeadsDir != "" {
		townCandidates, err := loadAgentBeadsFromDir(townBeadsDir, agentSourceTownIssues, agentSourceTownWisps)
		if err != nil {
			return nil, err
		}
		candidates = append(candidates, townCandidates...)
	}

	if currentBeadsDir == "" || (townBeadsDir != "" && sameBeadsDir(townBeadsDir, currentBeadsDir)) {
		return candidates, nil
	}

	rigCandidates, err := loadAgentBeadsFromDir(currentBeadsDir, agentSourceRigIssues, agentSourceRigWisps)
	if err != nil {
		return nil, err
	}
	candidates = append(candidates, rigCandidates...)
	return candidates, nil
}

// sameBeadsDir reports whether two beads directories are the same location,
// tolerating symlinked path prefixes (e.g. /var vs /private/var on macOS).
func sameBeadsDir(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}

func loadAgentBeadsFromDir(beadsDir string, issueSource, wispSource agentBeadSource) ([]agentBeadCandidate, error) {
	db := beads.NewWithBeadsDir(filepath.Dir(beadsDir), beadsDir)
	var candidates []agentBeadCandidate

	issues, err := listAgentIssues(db)
	if err != nil {
		return nil, fmt.Errorf("listing agent issues in %s: %w", beadsDir, err)
	}
	for _, issue := range issues {
		candidates = append(candidates, agentBeadCandidate{
			ID:       issue.ID,
			Source:   issueSource,
			BeadsDir: beadsDir,
			Status:   issue.Status,
			Issue:    issue,
		})
	}

	if wisps, err := db.List(beads.ListOptions{Ephemeral: true, Label: "gt:agent", Status: "all"}); err == nil {
		for _, wisp := range wisps {
			candidates = append(candidates, agentBeadCandidate{
				ID:       wisp.ID,
				Source:   wispSource,
				BeadsDir: beadsDir,
				Status:   wisp.Status,
				Issue:    wisp,
			})
		}
	}

	return candidates, nil
}

func listAgentIssues(db *beads.Beads) ([]*beads.Issue, error) {
	out, err := db.Run("list", "--label=gt:agent", "--include-infra", "--status=all", "--json", "--flat", "--no-pager", "--limit=0")
	if err != nil {
		return nil, err
	}
	if len(out) == 0 || !json.Valid(out) {
		return nil, nil
	}

	var issues []*beads.Issue
	if err := json.Unmarshal(out, &issues); err != nil {
		return nil, fmt.Errorf("parsing bd list output: %w", err)
	}
	return issues, nil
}

func agentBeadMatches(issue *beads.Issue, role, rig string) bool {
	if issue == nil {
		return false
	}

	fields := beads.ParseAgentFields(issue.Description)
	if fields.RoleType == role {
		if rig == "" || fields.Rig == rig {
			return true
		}
	}

	idRig, idRole, _, ok := beads.ParseAgentBeadID(issue.ID)
	if !ok || idRole != role {
		return false
	}
	if rig == "" {
		return idRig == ""
	}
	return idRig == rig
}

func pickBestAgentBead(candidates []agentBeadCandidate) (*agentBeadCandidate, error) {
	open := candidates[:0]
	for _, candidate := range candidates {
		if strings.EqualFold(candidate.Status, "closed") {
			continue
		}
		open = append(open, candidate)
	}
	if len(open) == 0 {
		return nil, nil
	}

	sort.Slice(open, func(i, j int) bool {
		leftRank := agentBeadSourceRank(open[i].Source)
		rightRank := agentBeadSourceRank(open[j].Source)
		if leftRank != rightRank {
			return leftRank < rightRank
		}
		return open[i].ID < open[j].ID
	})

	bestRank := agentBeadSourceRank(open[0].Source)
	var sameRank []string
	for _, candidate := range open {
		if agentBeadSourceRank(candidate.Source) != bestRank {
			break
		}
		sameRank = append(sameRank, candidate.ID)
	}
	if len(sameRank) > 1 {
		return nil, fmt.Errorf("multiple matching agent beads in %s: %s", open[0].Source, strings.Join(sameRank, ", "))
	}

	return &open[0], nil
}

func agentBeadSourceRank(source agentBeadSource) int {
	// Town first: agent beads live in the town DB, and the state/await
	// commands only operate there, so a stale rig-local copy must not win.
	switch source {
	case agentSourceTownWisps:
		return 0
	case agentSourceTownIssues:
		return 1
	case agentSourceRigWisps:
		return 2
	case agentSourceRigIssues:
		return 3
	default:
		return 99
	}
}

func agentBeadSourceIsTown(source agentBeadSource) bool {
	return source == agentSourceTownWisps || source == agentSourceTownIssues
}
