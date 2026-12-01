package cmd

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/steveyegge/gastown/internal/beads"
	"github.com/steveyegge/gastown/internal/deacon"
	"github.com/steveyegge/gastown/internal/polecat"
	"github.com/steveyegge/gastown/internal/workspace"
)

var heartbeatCmd = &cobra.Command{
	Use:     "heartbeat",
	GroupID: GroupDiag,
	Short:   "Update agent heartbeat state",
	Long: `Update the agent heartbeat with a specific state.

Used by agents to self-report their state to the witness. The witness reads
the heartbeat state instead of inferring it from timers (ZFC: gt-3vr5).

States:
  working  - Actively processing (default)
  idle     - Waiting for input
  exiting  - In gt done flow
  stuck    - Self-reporting stuck (triggers witness escalation)

Examples:
  gt heartbeat --state=stuck "blocked on auth issue"
  gt heartbeat --state=idle
  gt heartbeat --state=working
  gt heartbeat --refresh       # timestamp only; keeps state (polecat PostToolUse hook)`,
	RunE: runHeartbeat,
}

var (
	heartbeatState   string
	heartbeatRefresh bool
)

func init() {
	rootCmd.AddCommand(heartbeatCmd)
	heartbeatCmd.Flags().StringVar(&heartbeatState, "state", "working", "Agent state (working, idle, exiting, stuck)")
	heartbeatCmd.Flags().BoolVar(&heartbeatRefresh, "refresh", false, "Refresh the timestamp only, keeping the reported state; silent, always exits 0")
}

func runHeartbeat(cmd *cobra.Command, args []string) error {
	if heartbeatRefresh {
		refreshPolecatHeartbeat()
		return nil
	}

	sessionName := os.Getenv("GT_SESSION")
	if sessionName == "" {
		return fmt.Errorf("GT_SESSION not set (not running in a Gas Town session)")
	}

	townRoot, err := workspace.FindFromCwd()
	if err != nil || townRoot == "" {
		return fmt.Errorf("could not find town root: %v", err)
	}

	state := polecat.HeartbeatState(heartbeatState)
	switch state {
	case polecat.HeartbeatWorking, polecat.HeartbeatIdle, polecat.HeartbeatExiting, polecat.HeartbeatStuck:
		// valid
	default:
		return fmt.Errorf("invalid state %q (must be working, idle, exiting, or stuck)", heartbeatState)
	}

	context := ""
	if len(args) > 0 {
		context = strings.Join(args, " ")
	}

	polecat.TouchSessionHeartbeatWithState(townRoot, sessionName, state, context, "")

	// Deacon liveness has extra stores beyond session heartbeat. Keep the
	// generic heartbeat command and `gt deacon heartbeat` on one shared path.
	if os.Getenv("GT_ROLE") == "deacon" {
		if err := syncDeaconHeartbeatStores(townRoot, context); err != nil {
			fmt.Printf("warning: failed to touch deacon heartbeat file: %v\n", err)
		}
	}

	fmt.Printf("Heartbeat updated: state=%s\n", state)
	return nil
}

// deaconBeadHeartbeatSyncThreshold throttles agent-bead label refreshes from
// gt heartbeat: each refresh is a Dolt commit, so only sync when the label is
// stale enough to matter to watchers.
const deaconBeadHeartbeatSyncThreshold = deacon.HeartbeatStaleThreshold / 2

var deaconAgentBeadHeartbeatSync = syncDeaconAgentBeadHeartbeat

func syncDeaconHeartbeatStores(townRoot, action string) error {
	var err error
	if action != "" {
		err = deacon.TouchWithAction(townRoot, action, 0, 0)
	} else {
		err = deacon.Touch(townRoot)
	}
	deaconAgentBeadHeartbeatSync(townRoot)
	return err
}

// syncDeaconAgentBeadHeartbeat refreshes the heartbeat:EPOCH label on the
// Deacon's agent bead — the third heartbeat store, read by Witness
// second-order monitoring. Normally await-signal maintains it, but a Deacon
// session that never reaches await-signal (handoffs, long patrols, session
// limits) leaves it stale for hours and triggers false stuck escalations
// (hq-qxl9). Best-effort: failures are silent, liveness is already recorded
// in the other two stores.
func syncDeaconAgentBeadHeartbeat(townRoot string) {
	agentBead := beads.DeaconBeadIDTown()
	beadsDir := beads.ResolveBeadsDir(townRoot)

	labels, err := getAllAgentLabels(agentBead, beadsDir)
	if err != nil {
		return
	}
	for _, label := range labels {
		epochStr, ok := strings.CutPrefix(label, "heartbeat:")
		if !ok {
			continue
		}
		if epoch, err := strconv.ParseInt(epochStr, 10, 64); err == nil {
			if time.Since(time.Unix(epoch, 0)) < deaconBeadHeartbeatSyncThreshold {
				return
			}
		}
	}
	_ = updateAgentHeartbeat(agentBead, beadsDir)
}

// refreshPolecatHeartbeat backs `gt heartbeat --refresh`, which the polecat
// PostToolUse hook runs after every tool call. It keeps the heartbeat fresh
// while a polecat works between gt commands, so the witness does not treat a
// busy polecat as stalled (gt-19c). It runs on every tool call, so it prints
// nothing and ignores every failure. It does not fire during a single long
// tool call or model turn; stall detection also checks pane output for that.
func refreshPolecatHeartbeat() {
	sessionName := os.Getenv("GT_SESSION")
	if sessionName == "" || !strings.Contains(os.Getenv("GT_ROLE"), "polecat") {
		return
	}
	townRoot := detectTownRootFromCwd()
	if townRoot == "" {
		return
	}
	polecat.RefreshSessionHeartbeat(townRoot, sessionName)
}
