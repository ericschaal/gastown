package tmux

import (
	"strings"
	"testing"
	"time"
)

// TestAcceptWorkspaceTrustDialog_NoDialog verifies that when no trust dialog
// is present (agent prompt visible), the function returns quickly without error.
func TestAcceptWorkspaceTrustDialog_NoDialog(t *testing.T) {
	tm := newTestTmux(t)
	sessionName := "gt-test-trust-nodlg-" + t.Name()

	_ = tm.KillSession(sessionName)
	if err := tm.NewSession(sessionName, ""); err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer func() { _ = tm.KillSession(sessionName) }()

	// Session starts with a shell prompt containing ">", "$", or "%"
	// The polling loop should exit early when it sees the prompt.
	start := time.Now()
	err := tm.AcceptWorkspaceTrustDialog(sessionName)
	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("AcceptWorkspaceTrustDialog: %v", err)
	}

	// Should complete well before the 8s timeout since prompt is visible
	if elapsed > 6*time.Second {
		t.Errorf("took %v, expected early exit (< 6s)", elapsed)
	}
}

// TestAcceptWorkspaceTrustDialog_DetectsDialog verifies that when a trust
// dialog with "Yes" selected is shown, it is detected and accepted.
func TestAcceptWorkspaceTrustDialog_DetectsDialog(t *testing.T) {
	tm := newTestTmux(t)
	sessionName := "gt-test-trust-dlg-" + t.Name()

	_ = tm.KillSession(sessionName)
	if err := tm.NewSession(sessionName, ""); err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer func() { _ = tm.KillSession(sessionName) }()

	// Simulate the trust dialog. The trailing sleep keeps a shell prompt from
	// rendering below it (which would mark the dialog as stale).
	if err := tm.SendKeys(sessionName, `printf 'Quick safety check\n\xe2\x9d\xaf 1. Yes, I trust this folder\n  2. No, exit\n'; sleep 30`); err != nil {
		t.Fatalf("SendKeys: %v", err)
	}
	time.Sleep(300 * time.Millisecond)

	if err := tm.AcceptWorkspaceTrustDialog(sessionName); err != nil {
		t.Fatalf("AcceptWorkspaceTrustDialog: %v", err)
	}
}

// TestAcceptWorkspaceTrustDialog_RefusesUnverifiedNo verifies that when "No,
// exit" is selected and the cursor never moves onto "Yes" (static text), the
// function gives up with an error instead of pressing Enter on "No" (gt-38x).
func TestAcceptWorkspaceTrustDialog_RefusesUnverifiedNo(t *testing.T) {
	tm := newTestTmux(t)
	sessionName := "gt-test-trust-no-" + t.Name()

	_ = tm.KillSession(sessionName)
	if err := tm.NewSession(sessionName, ""); err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer func() { _ = tm.KillSession(sessionName) }()

	if err := tm.SendKeys(sessionName, `printf 'Quick safety check\n\xe2\x9d\xaf 1. No, exit\n  2. Yes, I trust this folder\n'; sleep 30`); err != nil {
		t.Fatalf("SendKeys: %v", err)
	}
	time.Sleep(300 * time.Millisecond)

	if err := tm.AcceptWorkspaceTrustDialog(sessionName); err == nil {
		t.Fatal("expected error when cursor cannot be verified on the trust option")
	}
}

// TestAcceptWorkspaceTrustDialog_DetectsCodexDialog verifies that Codex's
// workspace trust prompt is treated as a trust dialog instead of an agent prompt.
func TestAcceptWorkspaceTrustDialog_DetectsCodexDialog(t *testing.T) {
	tm := newTestTmux(t)
	sessionName := "gt-test-trust-codex-" + t.Name()

	_ = tm.KillSession(sessionName)
	if err := tm.NewSession(sessionName, ""); err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer func() { _ = tm.KillSession(sessionName) }()

	if err := tm.SendKeys(sessionName, "echo '> You are in /tmp/demo'; echo 'Do you trust the contents of this directory?'"); err != nil {
		t.Fatalf("SendKeys: %v", err)
	}
	time.Sleep(300 * time.Millisecond)

	if err := tm.AcceptWorkspaceTrustDialog(sessionName); err != nil {
		t.Fatalf("AcceptWorkspaceTrustDialog: %v", err)
	}
}

// TestAcceptBypassPermissionsWarning_NoDialog verifies that when no bypass
// permissions dialog is present, the function returns quickly without error.
func TestAcceptBypassPermissionsWarning_NoDialog(t *testing.T) {
	tm := newTestTmux(t)
	sessionName := "gt-test-bypass-nodlg-" + t.Name()

	_ = tm.KillSession(sessionName)
	if err := tm.NewSession(sessionName, ""); err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer func() { _ = tm.KillSession(sessionName) }()

	start := time.Now()
	err := tm.AcceptBypassPermissionsWarning(sessionName)
	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("AcceptBypassPermissionsWarning: %v", err)
	}

	if elapsed > 6*time.Second {
		t.Errorf("took %v, expected early exit (< 6s)", elapsed)
	}
}

// TestAcceptBypassPermissionsWarning_DetectsDialog verifies that when bypass
// permissions dialog text appears in the pane, it is detected and accepted.
func TestAcceptBypassPermissionsWarning_DetectsDialog(t *testing.T) {
	tm := newTestTmux(t)
	sessionName := "gt-test-bypass-dlg-" + t.Name()

	_ = tm.KillSession(sessionName)
	if err := tm.NewSession(sessionName, ""); err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer func() { _ = tm.KillSession(sessionName) }()

	// Simulate the bypass permissions dialog
	if err := tm.SendKeys(sessionName, "echo 'Bypass Permissions mode is enabled'"); err != nil {
		t.Fatalf("SendKeys: %v", err)
	}
	time.Sleep(300 * time.Millisecond)

	err := tm.AcceptBypassPermissionsWarning(sessionName)
	if err != nil {
		t.Fatalf("AcceptBypassPermissionsWarning: %v", err)
	}
}

// TestAcceptStartupDialogs_NoDialogs verifies the combined function returns
// quickly when no dialogs are present.
func TestAcceptStartupDialogs_NoDialogs(t *testing.T) {
	tm := newTestTmux(t)
	sessionName := "gt-test-startup-nodlg-" + t.Name()

	_ = tm.KillSession(sessionName)
	if err := tm.NewSession(sessionName, ""); err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer func() { _ = tm.KillSession(sessionName) }()

	start := time.Now()
	err := tm.AcceptStartupDialogs(sessionName)
	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("AcceptStartupDialogs: %v", err)
	}

	// Both dialog checks should early-exit when prompt is visible
	if elapsed > 12*time.Second {
		t.Errorf("took %v, expected faster completion", elapsed)
	}
}

// TestAcceptWorkspaceTrustDialog_InvalidSession verifies error handling
// when the session doesn't exist.
func TestAcceptWorkspaceTrustDialog_InvalidSession(t *testing.T) {
	tm := newTestTmux(t)

	// Should not panic or hang — should return nil after timeout
	err := tm.AcceptWorkspaceTrustDialog("gt-nonexistent-session-xyz")
	// CapturePane errors are retried until timeout, then returns nil
	if err != nil {
		t.Fatalf("expected nil error for nonexistent session, got: %v", err)
	}
}

// TestContainsPromptIndicator verifies the prompt detection helper
// recognizes various shell and agent prompt patterns.
func TestContainsPromptIndicator(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content string
		want    bool
	}{
		{"claude prompt", "Hello! How can I help?\n>", true},
		{"codex prompt", "Ready\n› ", true},
		{"bash prompt", "user@host:~$", true},
		{"zsh prompt", "╰─❯", true},
		{"root prompt", "root@host:~#", true},
		{"csh prompt", "host%", true},
		{"dialog text only", "Quick safety check\nDo you trust this folder?", false},
		{"empty", "", false},
		{"whitespace only", "   \n  \n  ", false},
		{"bypass dialog", "Bypass Permissions mode\n1. No\n2. Yes, I accept", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := containsPromptIndicator(tt.content)
			if got != tt.want {
				t.Errorf("containsPromptIndicator(%q) = %v, want %v", tt.content, got, tt.want)
			}
		})
	}
}

func TestContainsWorkspaceTrustDialog(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content string
		want    bool
	}{
		{"claude trust prompt", "Quick safety check\nDo you trust this folder?", true},
		{"codex trust prompt", "> You are in /tmp/demo\nDo you trust the contents of this directory?", true},
		{"bypass dialog", "Bypass Permissions mode\n1. No\n2. Yes, I accept", false},
		{"shell prompt", "user@host:~$", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := containsWorkspaceTrustDialog(tt.content)
			if got != tt.want {
				t.Errorf("containsWorkspaceTrustDialog(%q) = %v, want %v", tt.content, got, tt.want)
			}
		})
	}
}

func TestDecideTrustDialogAction(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content string
		want    trustDialogAction
	}{
		{
			// Captured from a real Claude Code session in a repo with a
			// .claude/settings.json SessionStart hook (gt-38x).
			name: "real claude dialog with hooks, no preselected",
			content: ` Accessing workspace:

 /tmp/trustprobe

 Quick safety check: Is this a project you created or one you trust? (Like your own code, a well-known open source
 project, or work from your team). If not, take a moment to review what's in this folder first.

 Claude Code'll be able to read, edit, and execute files here.

 ⚠ This folder configures hooks that can run commands without asking, declared in .claude/settings.json

 Trusting this folder loads .claude/settings.json (runs commands).
 Security guide

 ❯ No, exit
   Yes, I trust this folder

 Enter to confirm · Esc to cancel`,
			want: trustActionDown,
		},
		{
			name: "real claude dialog with hooks, after Down",
			content: ` Quick safety check: Is this a project you created or one you trust? (Like your own code, a well-known open source
 project, or work from your team). If not, take a moment to review what's in this folder first.

 Trusting this folder loads .claude/settings.json (runs commands).
 Security guide

   No, exit
 ❯ Yes, I trust this folder

 Enter to confirm · Esc to cancel`,
			want: trustActionEnter,
		},
		{
			name: "claude yes first, yes selected",
			content: `Quick safety check: Is this a project you created or one you trust?

 ❯ 1. Yes, I trust this folder
   2. No, exit

 Enter to confirm · Esc to cancel`,
			want: trustActionEnter,
		},
		{
			name: "claude no first, no selected (gt-38x)",
			content: `Quick safety check: Is this a project you created or one you trust?

 ❯ 1. No, exit
   2. Yes, I trust this folder

 Enter to confirm · Esc to cancel`,
			want: trustActionDown,
		},
		{
			name: "claude no first, yes selected after Down",
			content: `Quick safety check: Is this a project you created or one you trust?

   1. No, exit
 ❯ 2. Yes, I trust this folder

 Enter to confirm · Esc to cancel`,
			want: trustActionEnter,
		},
		{
			name: "claude yes first, no selected",
			content: `Quick safety check
   1. Yes, I trust this folder
 ❯ 2. No, exit`,
			want: trustActionUp,
		},
		{
			name: "unnumbered options in a box",
			content: `╭──────────────────────────────╮
│ Quick safety check           │
│ ❯ No, exit                   │
│   Yes, I trust this folder   │
╰──────────────────────────────╯`,
			want: trustActionDown,
		},
		{
			name:    "claude header only (partial render)",
			content: "Quick safety check: Is this a project you created or one you trust?",
			want:    trustActionWait,
		},
		{
			name: "claude options without visible cursor",
			content: `Quick safety check
   1. No, exit
   2. Yes, I trust this folder`,
			want: trustActionWait,
		},
		{
			name: "codex banner is not a cursor",
			content: `> You are in /tmp/demo

  Do you trust the contents of this directory?

› 1. Yes, continue
  2. No, quit`,
			want: trustActionEnter,
		},
		{
			name: "codex no selected",
			content: `> You are in /tmp/demo
  Do you trust the contents of this directory?
  1. Yes, continue
› 2. No, quit`,
			want: trustActionUp,
		},
		{
			name:    "codex header only keeps legacy Enter",
			content: "> You are in /tmp/demo\nDo you trust the contents of this directory?",
			want:    trustActionEnter,
		},
		{
			name: "stale options above the current dialog are ignored",
			content: `Quick safety check
 ❯ 1. Yes, I trust this folder
   2. No, exit
Quick safety check
 ❯ 1. No, exit
   2. Yes, I trust this folder`,
			want: trustActionDown,
		},
		{
			name: "stale dialog before a live prompt",
			content: `Quick safety check
 ❯ 1. No, exit
   2. Yes, I trust this folder
user@host:~$`,
			want: trustActionNone,
		},
		{
			name:    "no dialog",
			content: "Welcome to Claude Code\n>",
			want:    trustActionNone,
		},
		{
			name:    "bypass dialog is not a trust dialog",
			content: "Bypass Permissions mode\n❯ 1. No, exit\n  2. Yes, I accept",
			want:    trustActionNone,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, reason := decideTrustDialogAction(tt.content)
			if got != tt.want {
				t.Errorf("decideTrustDialogAction() = %v (reason %q), want %v", got, reason, tt.want)
			}
		})
	}
}

func TestContainsBlockingStartupDialog(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		content     string
		wantBlocked bool
		wantName    string
	}{
		{
			name: "codex update modal",
			content: `Update available! 0.137.0 -> 0.138.0
Update now
Skip
Skip until next version`,
			wantBlocked: true,
			wantName:    "codex update prompt",
		},
		{
			name:        "codex trust modal",
			content:     "> You are in /tmp/demo\nDo you trust the contents of this directory?",
			wantBlocked: true,
			wantName:    "workspace trust prompt",
		},
		{
			name:        "bypass modal",
			content:     "Bypass Permissions mode\n1. No\n2. Yes, I accept",
			wantBlocked: true,
			wantName:    "bypass permissions prompt",
		},
		{
			name:        "ready prompt",
			content:     "› ",
			wantBlocked: false,
		},
		{
			name: "stale bypass dialog before codex prompt",
			content: `Bypass Permissions mode
1. No
2. Yes, I accept
› `,
			wantBlocked: false,
		},
		{
			name: "stale bypass dialog before prompt and status",
			content: `Bypass Permissions mode
1. No
2. Yes, I accept
›
session ready`,
			wantBlocked: false,
		},
		{
			name: "stale trust dialog before shell prompt",
			content: `Quick safety check
Do you trust this folder?
user@host:~$`,
			wantBlocked: false,
		},
		{
			name: "old shell prompt before current bypass dialog",
			content: `user@host:~$
Bypass Permissions mode
1. No
2. Yes, I accept`,
			wantBlocked: true,
			wantName:    "bypass permissions prompt",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotName, gotBlocked := containsBlockingStartupDialog(tt.content)
			if gotBlocked != tt.wantBlocked {
				t.Fatalf("blocked = %v, want %v", gotBlocked, tt.wantBlocked)
			}
			if gotName != tt.wantName {
				t.Fatalf("name = %q, want %q", gotName, tt.wantName)
			}
		})
	}
}

func TestStartupDialogDismissKeys(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		wantName string
		wantKeys []string
	}{
		{
			name:     "trust dialog",
			content:  "Quick safety check\nDo you trust this folder?\n> 1. Yes, I trust this folder\n  2. No, exit",
			wantName: "workspace trust prompt",
			wantKeys: nil, // navigated with verification, not a fixed sequence (gt-38x)
		},
		{
			name:     "bypass permissions dialog",
			content:  "WARNING: Claude Code running in Bypass Permissions mode\n  1. No, exit\n  2. Yes, I accept",
			wantName: "bypass permissions prompt",
			wantKeys: []string{"Down", "Enter"},
		},
		{
			name:    "working agent output",
			content: "⏺ Bash(go build ./...)\n  ⎿  Running…\n✻ Compiling… (2m 10s · esc to interrupt)",
		},
		{
			name:    "dialog text in scrollback with prompt after it",
			content: "grep output: Bypass Permissions mode\n────────\n> \n────────",
		},
		{
			name:    "codex update prompt needs a human",
			content: "Update available!\n> Update now\n  Skip until next version",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotName, gotKeys := startupDialogDismissKeys(tt.content)
			if gotName != tt.wantName {
				t.Errorf("name = %q, want %q", gotName, tt.wantName)
			}
			if strings.Join(gotKeys, ",") != strings.Join(tt.wantKeys, ",") {
				t.Errorf("keys = %v, want %v", gotKeys, tt.wantKeys)
			}
		})
	}
}

// TestDismissVisibleStartupDialog_DismissesBypassPrompt verifies that a real
// pane showing the bypass permissions dialog receives Down+Enter.
func TestDismissVisibleStartupDialog_DismissesBypassPrompt(t *testing.T) {
	tm := newTestTmux(t)
	sessionName := "gt-test-visible-dismiss-" + t.Name()

	_ = tm.KillSession(sessionName)
	// The fake dialog blocks on read until a line arrives, like the real prompt.
	script := `printf 'WARNING: Claude Code running in Bypass Permissions mode\n  1. No, exit\n  2. Yes, I accept\n'; read answer; echo DIALOG-DISMISSED; sleep 30`
	if err := tm.NewSessionWithCommand(sessionName, "", "sh -c "+shellQuoteForTest(script)); err != nil {
		t.Fatalf("NewSessionWithCommand: %v", err)
	}
	defer func() { _ = tm.KillSession(sessionName) }()
	waitForPaneText(t, tm, sessionName, "Yes, I accept")

	dialog, err := tm.DismissVisibleStartupDialog(sessionName)
	if err != nil {
		t.Fatalf("DismissVisibleStartupDialog: %v", err)
	}
	if dialog != "bypass permissions prompt" {
		t.Fatalf("dialog = %q, want bypass permissions prompt", dialog)
	}
	waitForPaneText(t, tm, sessionName, "DIALOG-DISMISSED")
}

// TestDismissVisibleStartupDialog_LeavesWorkingPaneAlone verifies that no keys
// reach a pane that is not showing a startup dialog (gt-19c).
func TestDismissVisibleStartupDialog_LeavesWorkingPaneAlone(t *testing.T) {
	tm := newTestTmux(t)
	sessionName := "gt-test-visible-nodlg-" + t.Name()

	_ = tm.KillSession(sessionName)
	// Any key followed by Enter would end the read and print KEYS-RECEIVED.
	script := `echo 'Compiling... (esc to interrupt)'; read answer; echo KEYS-RECEIVED; sleep 30`
	if err := tm.NewSessionWithCommand(sessionName, "", "sh -c "+shellQuoteForTest(script)); err != nil {
		t.Fatalf("NewSessionWithCommand: %v", err)
	}
	defer func() { _ = tm.KillSession(sessionName) }()
	waitForPaneText(t, tm, sessionName, "Compiling")

	dialog, err := tm.DismissVisibleStartupDialog(sessionName)
	if err != nil {
		t.Fatalf("DismissVisibleStartupDialog: %v", err)
	}
	if dialog != "" {
		t.Fatalf("dialog = %q, want none", dialog)
	}
	time.Sleep(500 * time.Millisecond)
	content, err := tm.CapturePane(sessionName, 30)
	if err != nil {
		t.Fatalf("CapturePane: %v", err)
	}
	if strings.Contains(content, "KEYS-RECEIVED") {
		t.Fatalf("keys were sent to a pane without a startup dialog:\n%s", content)
	}
}

func TestDismissVisibleStartupDialog_InvalidSession(t *testing.T) {
	tm := newTestTmux(t)

	if _, err := tm.DismissVisibleStartupDialog("gt-nonexistent-session-visible-xyz"); err == nil {
		t.Error("expected error for nonexistent session, got nil")
	}
}

// TestGetWindowActivity_TracksOutputNotKeyInput shows why stall detection
// must not use session_activity: a pane that keeps writing output has a fresh
// window_activity while session_activity stays at session creation (gt-19c).
func TestGetWindowActivity_TracksOutputNotKeyInput(t *testing.T) {
	tm := newTestTmux(t)
	sessionName := "gt-test-window-activity-" + t.Name()

	_ = tm.KillSession(sessionName)
	script := `while :; do echo working; sleep 1; done`
	if err := tm.NewSessionWithCommand(sessionName, "", "sh -c "+shellQuoteForTest(script)); err != nil {
		t.Fatalf("NewSessionWithCommand: %v", err)
	}
	defer func() { _ = tm.KillSession(sessionName) }()

	time.Sleep(4 * time.Second)
	now := time.Now()

	sessionActivity, err := tm.GetSessionActivity(sessionName)
	if err != nil {
		t.Fatalf("GetSessionActivity: %v", err)
	}
	windowActivity, err := tm.GetWindowActivity(sessionName)
	if err != nil {
		t.Fatalf("GetWindowActivity: %v", err)
	}

	if age := now.Sub(windowActivity); age > 2500*time.Millisecond {
		t.Errorf("window activity age = %v, want fresh for a pane writing output every second", age)
	}
	// Informational only: stall detection no longer depends on session_activity.
	t.Logf("session_activity age = %v, window_activity age = %v",
		now.Sub(sessionActivity), now.Sub(windowActivity))
}

func TestGetWindowActivity_InvalidSession(t *testing.T) {
	tm := newTestTmux(t)

	if _, err := tm.GetWindowActivity("gt-nonexistent-session-activity-xyz"); err == nil {
		t.Error("expected error for nonexistent session, got nil")
	}
}

func waitForPaneText(t *testing.T, tm *Tmux, session, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var content string
	for time.Now().Before(deadline) {
		var err error
		content, err = tm.CapturePane(session, 30)
		if err == nil && strings.Contains(content, want) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("pane never showed %q:\n%s", want, content)
}

func shellQuoteForTest(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// TestDismissVisibleStartupDialog_RefusesUnverifiedTrustDialog verifies that a
// stalled session showing a trust dialog with "No, exit" selected is not sent
// a blind Enter (gt-38x): the call errors so the witness escalates instead.
func TestDismissVisibleStartupDialog_RefusesUnverifiedTrustDialog(t *testing.T) {
	tm := newTestTmux(t)
	sessionName := "gt-test-blind-trust-no-" + t.Name()

	_ = tm.KillSession(sessionName)
	if err := tm.NewSession(sessionName, ""); err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer func() { _ = tm.KillSession(sessionName) }()

	if err := tm.SendKeys(sessionName, `printf 'Quick safety check\n\xe2\x9d\xaf 1. No, exit\n  2. Yes, I trust this folder\n'; sleep 30`); err != nil {
		t.Fatalf("SendKeys: %v", err)
	}
	time.Sleep(300 * time.Millisecond)

	dialog, err := tm.DismissVisibleStartupDialog(sessionName)
	if err == nil {
		t.Fatal("expected error when trust dialog selection cannot be verified")
	}
	if dialog != "workspace trust prompt" {
		t.Errorf("dialog = %q, want %q", dialog, "workspace trust prompt")
	}
}
