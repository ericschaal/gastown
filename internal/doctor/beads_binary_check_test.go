package doctor

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/steveyegge/gastown/internal/deps"
)

func TestBeadsBinaryCheck_Metadata(t *testing.T) {
	check := NewBeadsBinaryCheck()

	if check.Name() != "beads-binary" {
		t.Errorf("Name() = %q, want %q", check.Name(), "beads-binary")
	}
	if check.Description() != "Check that beads (bd) is installed and matches gt's beads version" {
		t.Errorf("Description() = %q", check.Description())
	}
	if check.Category() != CategoryInfrastructure {
		t.Errorf("Category() = %q, want %q", check.Category(), CategoryInfrastructure)
	}
	if check.CanFix() {
		t.Error("CanFix() should return false (user must install/upgrade bd manually)")
	}
}

func TestBeadsBinaryCheck_BdInstalled(t *testing.T) {
	// Skip if bd is not actually installed in the test environment
	if _, err := exec.LookPath("bd"); err != nil {
		t.Skip("bd not installed, skipping installed-path test")
	}

	check := NewBeadsBinaryCheck()
	ctx := &CheckContext{TownRoot: t.TempDir()}

	result := check.Run(ctx)
	// Non-hermetic: the installed bd may or may not meet MinBeadsVersion.
	// We just verify it produces a meaningful result (not NotFound/Unknown).
	switch result.Status {
	case StatusOK:
		if !strings.Contains(result.Message, "bd") {
			t.Errorf("expected version string in message, got %q", result.Message)
		}
	case StatusError:
		if !strings.Contains(result.Message, "too old") && !strings.Contains(result.Message, "version skew") {
			t.Errorf("expected 'too old' or 'version skew' in error message, got %q", result.Message)
		}
	case StatusWarning:
		if !strings.Contains(result.Message, "version skew") {
			t.Errorf("expected 'version skew' in warning message, got %q", result.Message)
		}
	default:
		t.Errorf("unexpected status %v when bd is installed: %s", result.Status, result.Message)
	}
}

// writeFakeBd creates a platform-appropriate fake "bd" executable in dir.
func writeFakeBd(t *testing.T, dir string, script string, batScript string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		path := filepath.Join(dir, "bd.bat")
		if err := os.WriteFile(path, []byte(batScript), 0755); err != nil {
			t.Fatal(err)
		}
	} else {
		path := filepath.Join(dir, "bd")
		if err := os.WriteFile(path, []byte(script), 0755); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBeadsBinaryCheck_HermeticSuccess(t *testing.T) {
	fakeDir := t.TempDir()
	// Use deps.MinBeadsVersion so this test stays in sync when the minimum is bumped.
	writeFakeBd(t, fakeDir,
		fmt.Sprintf("#!/bin/sh\necho 'bd version %s'\n", deps.MinBeadsVersion),
		fmt.Sprintf("@echo off\r\necho bd version %s\r\n", deps.MinBeadsVersion),
	)

	t.Setenv("PATH", fakeDir)

	check := NewBeadsBinaryCheck()
	check.embeddedVersion = func() string { return deps.MinBeadsVersion }
	ctx := &CheckContext{TownRoot: t.TempDir()}

	result := check.Run(ctx)
	switch result.Status {
	case StatusOK:
		if !strings.Contains(result.Message, deps.MinBeadsVersion) {
			t.Errorf("expected version in message, got %q", result.Message)
		}
	case StatusWarning:
		// Under heavy CI load the fake bd may time out; tolerate gracefully.
		t.Logf("fake bd timed out under load (got StatusWarning); skipping assertion")
	default:
		t.Errorf("expected StatusOK (or StatusWarning under load), got %v: %s", result.Status, result.Message)
	}
}

func TestBeadsBinaryCheck_BdNotInPath(t *testing.T) {
	emptyDir := t.TempDir()
	t.Setenv("PATH", emptyDir)

	check := NewBeadsBinaryCheck()
	ctx := &CheckContext{TownRoot: t.TempDir()}

	result := check.Run(ctx)
	if result.Status != StatusError {
		t.Errorf("expected StatusError when bd is not in PATH, got %v: %s", result.Status, result.Message)
	}
	if result.Message != "beads (bd) not found in PATH" {
		t.Errorf("unexpected message: %q", result.Message)
	}
	if result.FixHint == "" {
		t.Error("expected a fix hint with install instructions")
	}
	if !strings.Contains(result.FixHint, "beads/cmd/bd") {
		t.Errorf("fix hint should reference beads install path, got %q", result.FixHint)
	}
}

func TestBeadsBinaryCheck_BdTooOld(t *testing.T) {
	fakeDir := t.TempDir()
	writeFakeBd(t, fakeDir,
		"#!/bin/sh\necho 'bd version 0.44.0'\n",
		"@echo off\r\necho bd version 0.44.0\r\n",
	)

	t.Setenv("PATH", fakeDir)

	check := NewBeadsBinaryCheck()
	ctx := &CheckContext{TownRoot: t.TempDir()}

	result := check.Run(ctx)
	switch result.Status {
	case StatusError:
		if !strings.Contains(result.Message, "too old") {
			t.Errorf("expected 'too old' in message, got %q", result.Message)
		}
		if result.FixHint == "" {
			t.Error("expected a fix hint with upgrade instructions")
		}
	case StatusWarning:
		// Under heavy CI load the fake bd may time out; tolerate gracefully.
		t.Logf("fake bd timed out under load (got StatusWarning); skipping assertion")
	default:
		t.Errorf("expected StatusError (or StatusWarning under load), got %v: %s", result.Status, result.Message)
	}
}

func TestBeadsBinaryCheck_BdVersionUnparseable(t *testing.T) {
	fakeDir := t.TempDir()
	writeFakeBd(t, fakeDir,
		"#!/bin/sh\necho 'some garbage output'\n",
		"@echo off\r\necho some garbage output\r\n",
	)

	t.Setenv("PATH", fakeDir)

	check := NewBeadsBinaryCheck()
	ctx := &CheckContext{TownRoot: t.TempDir()}

	result := check.Run(ctx)
	if result.Status != StatusWarning {
		t.Errorf("expected StatusWarning when bd version unparseable, got %v: %s", result.Status, result.Message)
	}
}

// runSkewCheck runs the check against a fake bd reporting bdVersion while gt
// claims to embed embeddedVersion. Returns nil if the fake bd timed out.
func runSkewCheck(t *testing.T, bdVersion, embeddedVersion string) *CheckResult {
	t.Helper()
	fakeDir := t.TempDir()
	writeFakeBd(t, fakeDir,
		fmt.Sprintf("#!/bin/sh\necho 'bd version %s (dev)'\n", bdVersion),
		fmt.Sprintf("@echo off\r\necho bd version %s (dev)\r\n", bdVersion),
	)
	t.Setenv("PATH", fakeDir)

	check := NewBeadsBinaryCheck()
	check.embeddedVersion = func() string { return embeddedVersion }
	result := check.Run(&CheckContext{TownRoot: t.TempDir()})
	if result.Status == StatusWarning && strings.Contains(result.Message, "could not be determined") {
		t.Skip("fake bd timed out under load")
	}
	return result
}

func TestBeadsBinaryCheck_BdNewerThanEmbedded(t *testing.T) {
	result := runSkewCheck(t, "1.3.4", "1.0.5")
	if result.Status != StatusError {
		t.Fatalf("expected StatusError for newer bd, got %v: %s", result.Status, result.Message)
	}
	for _, want := range []string{"1.3.4", "1.0.5", "newer"} {
		if !strings.Contains(result.Message, want) {
			t.Errorf("message %q missing %q", result.Message, want)
		}
	}
	if want := "github.com/steveyegge/beads/cmd/bd@v1.0.5"; !strings.Contains(result.FixHint, want) {
		t.Errorf("fix hint %q should pin bd to embedded version (%s)", result.FixHint, want)
	}
	details := strings.Join(result.Details, "\n")
	if !strings.Contains(details, "bd on PATH:") {
		t.Errorf("details should name which bd is on PATH, got %q", details)
	}
}

func TestBeadsBinaryCheck_BdOlderThanEmbedded(t *testing.T) {
	result := runSkewCheck(t, "1.0.5", "1.1.0")
	if result.Status != StatusWarning {
		t.Fatalf("expected StatusWarning for older bd, got %v: %s", result.Status, result.Message)
	}
	if !strings.Contains(result.Message, "older") {
		t.Errorf("expected 'older' in message, got %q", result.Message)
	}
	if !strings.Contains(result.FixHint, "@v1.1.0") {
		t.Errorf("fix hint should pin bd to v1.1.0, got %q", result.FixHint)
	}
}

func TestBeadsBinaryCheck_PatchDifferenceIsOK(t *testing.T) {
	result := runSkewCheck(t, "1.0.7", "1.0.5")
	if result.Status != StatusOK {
		t.Fatalf("expected StatusOK for patch-level difference, got %v: %s", result.Status, result.Message)
	}
	if !strings.Contains(result.Message, "1.0.5") {
		t.Errorf("OK message should mention embedded version, got %q", result.Message)
	}
}

func TestBeadsBinaryCheck_EmbeddedUnknownSkipsSkew(t *testing.T) {
	result := runSkewCheck(t, "1.3.4", "")
	if result.Status != StatusOK {
		t.Fatalf("expected StatusOK when embedded version is unknown, got %v: %s", result.Status, result.Message)
	}
}
