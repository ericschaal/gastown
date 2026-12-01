package cmd

import (
	"strings"
	"testing"
)

func TestBeadsSkewError(t *testing.T) {
	const pin = "github.com/steveyegge/beads/cmd/bd@v1.0.5"

	if err := beadsSkewError("1.0.5", "1.0.5", pin); err != nil {
		t.Errorf("matching versions: unexpected error %v", err)
	}
	if err := beadsSkewError("1.0.9", "1.0.5", pin); err != nil {
		t.Errorf("patch difference: unexpected error %v", err)
	}
	if err := beadsSkewError("1.3.4", "", pin); err != nil {
		t.Errorf("unknown embedded version: unexpected error %v", err)
	}

	err := beadsSkewError("1.3.4", "1.0.5", pin)
	if err == nil {
		t.Fatal("newer bd: expected error")
	}
	for _, want := range []string{"1.3.4", "1.0.5", "newer", pin} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("newer bd error %q missing %q", err, want)
		}
	}

	err = beadsSkewError("1.0.5", "1.1.0", pin)
	if err == nil || !strings.Contains(err.Error(), "older") {
		t.Errorf("older bd: expected 'older' error, got %v", err)
	}
}
