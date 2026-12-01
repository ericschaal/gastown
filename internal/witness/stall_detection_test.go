package witness

import (
	"testing"
	"time"

	"github.com/steveyegge/gastown/internal/polecat"
)

func TestIsStartupStallCandidate(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	const (
		stallThreshold = 90 * time.Second
		activityGrace  = 60 * time.Second
	)
	staleHB := &polecat.SessionHeartbeat{
		Timestamp: now.Add(-polecat.SessionHeartbeatStaleThreshold - time.Minute),
		State:     polecat.HeartbeatWorking,
	}
	freshHB := &polecat.SessionHeartbeat{
		Timestamp: now.Add(-30 * time.Second),
		State:     polecat.HeartbeatWorking,
	}

	tests := []struct {
		name       string
		hb         *polecat.SessionHeartbeat
		created    time.Time
		lastOutput time.Time
		want       bool
	}{
		{
			// gt-19c: busy in a long build, heartbeat stale, nobody typing into
			// the session (old session_activity), but the pane keeps writing.
			name:       "working session with fresh output is not stalled",
			hb:         staleHB,
			created:    now.Add(-30 * time.Minute),
			lastOutput: now,
			want:       false,
		},
		{
			name:       "fresh v2 heartbeat is not stalled even when quiet",
			hb:         freshHB,
			created:    now.Add(-30 * time.Minute),
			lastOutput: now.Add(-10 * time.Minute),
			want:       false,
		},
		{
			name:       "young session is not stalled",
			hb:         nil,
			created:    now.Add(-30 * time.Second),
			lastOutput: now.Add(-30 * time.Second),
			want:       false,
		},
		{
			name:       "old quiet session without heartbeat is a candidate",
			hb:         nil,
			created:    now.Add(-5 * time.Minute),
			lastOutput: now.Add(-4 * time.Minute),
			want:       true,
		},
		{
			name:       "old quiet session with stale heartbeat is a candidate",
			hb:         staleHB,
			created:    now.Add(-30 * time.Minute),
			lastOutput: now.Add(-2 * time.Minute),
			want:       true,
		},
		{
			name: "fresh v1 heartbeat does not skip the output check",
			hb: &polecat.SessionHeartbeat{
				Timestamp: now.Add(-10 * time.Second),
			},
			created:    now.Add(-5 * time.Minute),
			lastOutput: now.Add(-4 * time.Minute),
			want:       true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isStartupStallCandidate(tt.hb, now, tt.created, tt.lastOutput, stallThreshold, activityGrace)
			if got != tt.want {
				t.Errorf("isStartupStallCandidate() = %v, want %v", got, tt.want)
			}
		})
	}
}
