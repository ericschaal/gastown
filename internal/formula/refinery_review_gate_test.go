package formula

import (
	"strings"
	"testing"
)

// refineryReviewGateSection returns the merge-push Step 1.7 text (pr-mode
// review gate), up to the post-merge cleanup step.
func refineryReviewGateSection(t *testing.T) string {
	t.Helper()
	f := loadRefineryPatrolFormula(t)
	desc := requireFormulaStep(t, f, "merge-push").Description

	start := strings.Index(desc, "**Step 1.7 (pr only)")
	if start < 0 {
		t.Fatal("merge-push missing Step 1.7 (pr only) review gate")
	}
	end := strings.Index(desc[start:], "**Step 2: Post-merge cleanup")
	if end < 0 {
		t.Fatal("merge-push missing Step 2 after Step 1.7")
	}
	return desc[start : start+end]
}

// gt-47w: Step 1.7 must honor require_review instead of always demanding APPROVED.
func TestRefineryPatrolReviewGateHonorsRequireReview(t *testing.T) {
	section := refineryReviewGateSection(t)

	if !strings.Contains(section, "require_review = {{require_review}}") {
		t.Fatal("Step 1.7 must render the require_review config var")
	}
	if strings.Contains(section, "DO NOT merge a PR that has not been explicitly approved") {
		t.Fatal("Step 1.7 still unconditionally requires an approved review")
	}

	required := []struct {
		name, text string
	}{
		{"unreviewed PR merges when review not required",
			"**If REVIEW_REQUIRED or empty and require_review = false:**\nNo review is required. Proceed to merge"},
		{"unreviewed PR waits when review required",
			"**If REVIEW_REQUIRED or empty and require_review = true (not yet reviewed):**\nDo NOT merge."},
		{"changes requested blocks in both modes",
			"**If CHANGES_REQUESTED (both modes):**"},
		{"review-rejected FIX_NEEDED still sent",
			"Failure-Type: review-rejected"},
		{"decision table covers unreviewed + require_review=false",
			"| `REVIEW_REQUIRED` or empty | Proceed to merge | Skip merge"},
		// reviewDecision is empty on repos without required reviews, so a
		// changes-requested review must also be detected via latestReviews.
		{"changes requested detected without required-review rule",
			`select(.state=="CHANGES_REQUESTED")`},
		{"latestReviews signal folds into CHANGES_REQUESTED",
			`[ "${CHANGES_REQ:-0}" -gt 0 ]; then` + "\n  REVIEW_DECISION=CHANGES_REQUESTED"},
		{"mergeable state checked before merge",
			"--json mergeable -q '.mergeable'"},
		{"UNKNOWN mergeable re-queried before deferring",
			`[ "$MERGEABLE" != "UNKNOWN" ] && break`},
		{"conflicting PR not merged",
			"`CONFLICTING`: do NOT merge."},
	}
	for _, r := range required {
		if !strings.Contains(section, r.text) {
			t.Errorf("Step 1.7: %s: missing %q", r.name, r.text)
		}
	}

	// Branch protection must not be bypassed when require_review=false.
	if strings.Contains(section, "gh pr merge \"$PR_URL\" --repo \"$REPO_URL\" --merge --admin") {
		t.Error("Step 1.7 must not bypass branch protection with --admin")
	}
}

// gt-47w: with require_review=true, a PR authored by the refinery's own gh
// account can never be approved, so the refinery must escalate (once).
func TestRefineryPatrolReviewGateEscalatesSelfAuthoredPR(t *testing.T) {
	section := refineryReviewGateSection(t)

	for _, want := range []string{
		"--json author -q '.author.login'",
		"GH_LOGIN=$(gh api user -q '.login')",
		`[ "$PR_AUTHOR" = "$GH_LOGIN" ]`,
		"gt escalate ",
		`--fingerprint "refinery:self-authored-pr:<rig>:${PR_NUMBER}"`,
	} {
		if !strings.Contains(section, want) {
			t.Errorf("self-authored escalation missing %q", want)
		}
	}

	// The escalate command spans several lines; the TOML must keep the shell
	// line continuations (written as \\ in the basic string) intact.
	if !strings.Contains(section, "(self-authored)\" \\\n    --severity high") {
		t.Error("escalate command lost its shell line continuation after TOML parsing")
	}
}
