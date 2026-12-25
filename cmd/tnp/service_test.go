package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetServiceAutostartChangesOnlyBootEnablement(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "enabled")
	logPath := filepath.Join(dir, "calls")
	script := "#!/bin/sh\n" +
		"printf '%s\\n' \"$*\" >> '" + logPath + "'\n" +
		"case \"$1\" in\n" +
		"  enable) printf enabled > '" + statePath + "' ;;\n" +
		"  disable) printf disabled > '" + statePath + "' ;;\n" +
		"  is-enabled) cat '" + statePath + "' ;;\n" +
		"  *) exit 2 ;;\n" +
		"esac\n"
	binDir := filepath.Join(dir, "bin")
	if err := os.Mkdir(binDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "systemctl"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := os.WriteFile(statePath, []byte("disabled"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, enabled := range []bool{true, false} {
		if err := setServiceAutostart(context.Background(), enabled); err != nil {
			t.Fatalf("setServiceAutostart(%t): %v", enabled, err)
		}
		want := "disabled"
		if enabled {
			want = "enabled"
		}
		state, err := os.ReadFile(statePath)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(string(state)); got != want {
			t.Errorf("systemd enablement = %q, want %q", got, want)
		}
	}

	calls, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.TrimSpace(string(calls))
	if strings.Contains(got, " stop ") || strings.Contains(got, " restart ") || strings.Contains(got, " --now") {
		t.Errorf("autostart change stopped/restarted the live service: %q", got)
	}
	if !strings.Contains(got, "enable gre-panel") || !strings.Contains(got, "disable gre-panel") {
		t.Errorf("systemd enable/disable was not invoked for the panel service: %q", got)
	}
}

func TestParseUpdateVersionAcceptsThePinnedRelease(t *testing.T) {
	for _, args := range [][]string{{"--version", "v0.2.29"}} {
		got, err := parseUpdateVersion(args)
		if err != nil || got != "v0.2.29" {
			t.Errorf("parseUpdateVersion(%v) = %q, %v; want v0.2.29", args, got, err)
		}
	}
}
