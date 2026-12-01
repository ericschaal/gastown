package cmd

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/steveyegge/gastown/internal/polecat"
)

// newRefreshTestTown makes an isolated town and runs the test from inside it,
// so workspace detection never resolves to a real town.
func newRefreshTestTown(t *testing.T) string {
	t.Helper()
	townRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(townRoot, "mayor"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(townRoot, "mayor", "town.json"), []byte(`{"name":"test"}`), 0644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(townRoot)
	t.Setenv("GT_TOWN_ROOT", townRoot)
	t.Setenv("GT_ROOT", townRoot)
	return townRoot
}

func TestRefreshPolecatHeartbeat_KeepsExitingState(t *testing.T) {
	townRoot := newRefreshTestTown(t)
	const session = "gt-testrig-p-toast"
	t.Setenv("GT_SESSION", session)
	t.Setenv("GT_ROLE", "testrig/polecats/toast")

	polecat.TouchSessionHeartbeatWithState(townRoot, session, polecat.HeartbeatExiting, "gt done", "gt-abc")

	refreshPolecatHeartbeat()

	hb := polecat.ReadSessionHeartbeat(townRoot, session)
	if hb == nil || hb.State != polecat.HeartbeatExiting {
		t.Fatalf("heartbeat = %+v, want state exiting kept", hb)
	}
	if time.Since(hb.Timestamp) > 5*time.Second {
		t.Errorf("timestamp not refreshed: %v", hb.Timestamp)
	}
}

func TestRefreshPolecatHeartbeat_SkipsNonPolecats(t *testing.T) {
	townRoot := newRefreshTestTown(t)
	const session = "gt-testrig-crew-max"
	t.Setenv("GT_SESSION", session)
	t.Setenv("GT_ROLE", "testrig/crew/max")

	refreshPolecatHeartbeat()

	if hb := polecat.ReadSessionHeartbeat(townRoot, session); hb != nil {
		t.Errorf("non-polecat got a heartbeat: %+v", hb)
	}
}

func TestRefreshPolecatHeartbeat_NoSessionIsSilentNoop(t *testing.T) {
	newRefreshTestTown(t)
	t.Setenv("GT_SESSION", "")
	t.Setenv("GT_ROLE", "testrig/polecats/toast")

	refreshPolecatHeartbeat() // must not panic or write anything
}
