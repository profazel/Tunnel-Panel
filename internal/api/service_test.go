package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/drs/gre-panel/internal/exec"
)

func systemServiceHarness(t *testing.T, restart func(string)) (*harness, *exec.FakeRunner) {
	t.Helper()
	runner := exec.NewFakeRunner()
	h := newHarnessWith(t, testWebPath, func(d *Deps) {
		d.Config.SystemctlBin = "/bin/systemctl"
		d.SystemctlRunner = runner
		d.UnderSystemd = true
		d.Restart = restart
	})
	return h, runner
}

func TestSystemServiceControlsReadBootStateAndDoNotStopTheLivePanel(t *testing.T) {
	enabled := "enabled"
	runner := exec.NewFakeRunner()
	runner.Handler = func(argv []string) (exec.Result, error) {
		if len(argv) < 2 {
			t.Fatalf("unexpected systemctl arguments: %v", argv)
		}
		switch argv[1] {
		case "show":
			return exec.Result{Stdout: "LoadState=loaded\nActiveState=active\nUnitFileState=" + enabled + "\n"}, nil
		case "enable":
			enabled = "enabled"
		case "disable":
			enabled = "disabled"
		default:
			t.Fatalf("unexpected systemctl command: %v", argv)
		}
		return exec.Result{}, nil
	}
	h := newHarnessWith(t, testWebPath, func(d *Deps) {
		d.Config.SystemctlBin = "/bin/systemctl"
		d.SystemctlRunner = runner
		d.UnderSystemd = true
		d.Restart = func(string) {}
	})
	c, api := session(t, h)

	resp, body := c.request(http.MethodGet, api+"/system/service", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /system/service = %d\nbody: %s", resp.StatusCode, body)
	}
	var status systemServiceStatus
	if err := json.Unmarshal(body, &status); err != nil {
		t.Fatal(err)
	}
	if !status.Installed || !status.Active || !status.Autostart ||
		!status.CanRestart || !status.CanSetAutostart {
		t.Fatalf("unexpected service status: %+v", status)
	}

	resp, body = c.request(http.MethodPut, api+"/system/service/autostart", map[string]bool{"enabled": false})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /system/service/autostart = %d\nbody: %s", resp.StatusCode, body)
	}
	if err := json.Unmarshal(body, &status); err != nil {
		t.Fatal(err)
	}
	if !status.Active || status.Autostart || status.UnitFileState != "disabled" {
		t.Fatalf("disabling boot start changed the running service or was not verified: %+v", status)
	}
	for _, line := range runner.CommandLines() {
		if strings.Contains(line, " stop ") || strings.Contains(line, " restart ") ||
			strings.Contains(line, " --now") {
			t.Errorf("changing autostart stopped/restarted the live service: %q", line)
		}
	}
}

func TestSystemServiceRestartRespondsBeforeRequestingGracefulRestart(t *testing.T) {
	var calls []string
	h, runner := systemServiceHarness(t, func(reason string) { calls = append(calls, reason) })
	runner.Handler = func(argv []string) (exec.Result, error) {
		return exec.Result{Stdout: "LoadState=loaded\nActiveState=active\nUnitFileState=enabled\n"}, nil
	}
	c, api := session(t, h)

	resp, body := c.request(http.MethodPost, api+"/system/service/restart", nil)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("POST /system/service/restart = %d\nbody: %s", resp.StatusCode, body)
	}
	var result map[string]any
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatal(err)
	}
	if result["restarting"] != true {
		t.Fatalf("restart response = %v", result)
	}
	if len(calls) != 1 || !strings.Contains(calls[0], "operator requested") {
		t.Fatalf("graceful restart requests = %v", calls)
	}
}

func TestSystemServiceControlsAreUnavailableOutsideSystemd(t *testing.T) {
	h, _ := systemServiceHarness(t, nil)
	h.server.underSystemd = false
	c, api := session(t, h)

	resp, body := c.request(http.MethodGet, api+"/system/service", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /system/service = %d\nbody: %s", resp.StatusCode, body)
	}
	var status systemServiceStatus
	if err := json.Unmarshal(body, &status); err != nil {
		t.Fatal(err)
	}
	if status.CanRestart || status.CanSetAutostart || status.Reason == "" {
		t.Fatalf("non-systemd status offers unavailable controls: %+v", status)
	}

	resp, body = c.request(http.MethodPost, api+"/system/service/restart", nil)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("POST /system/service/restart = %d, want 503\nbody: %s", resp.StatusCode, body)
	}
}
