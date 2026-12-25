package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/drs/gre-panel/internal/i18n"
	"github.com/drs/gre-panel/internal/model"
)

const panelServiceUnit = "gre-panel"

type systemServiceStatus struct {
	Installed       bool   `json:"installed"`
	Active          bool   `json:"active"`
	ActiveState     string `json:"active_state"`
	Autostart       bool   `json:"autostart"`
	UnitFileState   string `json:"unit_file_state"`
	CanRestart      bool   `json:"can_restart"`
	CanSetAutostart bool   `json:"can_set_autostart"`
	Reason          string `json:"reason,omitempty"`
}

func (s *Server) systemServiceStatus(ctx context.Context) (systemServiceStatus, error) {
	status := systemServiceStatus{
		CanRestart:      s.underSystemd && s.restart != nil,
		CanSetAutostart: s.underSystemd && s.systemctlRunner != nil && s.cfg.SystemctlBin != "",
	}
	if !status.CanSetAutostart {
		status.Reason = i18n.T(ctx, "Panel service controls require a systemd-managed installation.")
		return status, nil
	}

	result, err := s.systemctlRunner.Run(ctx, []string{
		s.cfg.SystemctlBin, "show", panelServiceUnit,
		"--property=LoadState", "--property=ActiveState", "--property=UnitFileState",
	})
	if err != nil {
		return status, i18n.Errorf(ctx, "reading the panel service state: %w", err)
	}

	properties := make(map[string]string, 3)
	for _, line := range strings.Split(strings.TrimSpace(result.Stdout), "\n") {
		name, value, ok := strings.Cut(line, "=")
		if ok {
			properties[name] = value
		}
	}
	loadState := properties["LoadState"]
	if loadState == "" {
		return status, i18n.Errorf(ctx, "systemctl returned no LoadState for %s", panelServiceUnit)
	}
	if loadState != "loaded" {
		status.Reason = i18n.T(ctx, "The %s systemd unit is %s.", panelServiceUnit, loadState)
		status.CanRestart = false
		status.CanSetAutostart = false
		return status, nil
	}

	status.Installed = true
	status.ActiveState = properties["ActiveState"]
	status.Active = status.ActiveState == "active"
	status.UnitFileState = properties["UnitFileState"]
	status.Autostart = strings.HasPrefix(status.UnitFileState, "enabled")
	return status, nil
}

func (s *Server) handleGetSystemService(w http.ResponseWriter, r *http.Request) {
	status, err := s.systemServiceStatus(r.Context())
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, CodeUnavailable, err.Error(), "", nil)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleRestartSystemService(w http.ResponseWriter, r *http.Request) {
	status, err := s.systemServiceStatus(r.Context())
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, CodeUnavailable, err.Error(), "", nil)
		return
	}
	if !status.Installed || !status.CanRestart {
		writeError(w, http.StatusServiceUnavailable, CodeUnavailable,
			status.Reason, "", nil)
		return
	}

	s.writeAudit(r, model.AuditActionPanelServiceControl, "PanelService", "restart",
		map[string]any{"action": "restart"})
	writeJSON(w, http.StatusAccepted, map[string]any{
		"restarting": true,
		"detail":     i18n.T(r.Context(), "The panel is restarting. Its managed tunnel and forwarding services are not stopped."),
	})
	s.restart("an operator requested a panel service restart")
}

type systemAutostartRequest struct {
	Enabled bool `json:"enabled"`
}

func (s *Server) handleSetSystemAutostart(w http.ResponseWriter, r *http.Request) {
	var request systemAutostartRequest
	if err := decodeStrict(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, CodeInvalidRequest,
			i18n.T(r.Context(), "The request body is not valid JSON for this endpoint: %s", err), "", nil)
		return
	}

	status, err := s.systemServiceStatus(r.Context())
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, CodeUnavailable, err.Error(), "", nil)
		return
	}
	if !status.Installed || !status.CanSetAutostart {
		writeError(w, http.StatusServiceUnavailable, CodeUnavailable,
			status.Reason, "", nil)
		return
	}

	action := "disable"
	if request.Enabled {
		action = "enable"
	}
	_, err = s.systemctlRunner.Run(r.Context(), []string{
		s.cfg.SystemctlBin, action, panelServiceUnit,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, CodeInternal,
			i18n.Errorf(r.Context(), "systemctl %s %s failed: %w", action, panelServiceUnit, err).Error(), "", nil)
		return
	}

	status, err = s.systemServiceStatus(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, CodeInternal,
			i18n.Errorf(r.Context(), "the autostart change ran but could not be verified: %w", err).Error(), "", nil)
		return
	}
	if status.Autostart != request.Enabled {
		writeError(w, http.StatusInternalServerError, CodeInternal,
			i18n.T(r.Context(), "after requesting autostart %s, systemd reports %q",
				action, status.UnitFileState), "", nil)
		return
	}

	s.writeAudit(r, model.AuditActionPanelServiceControl, "PanelService", "autostart",
		map[string]any{"action": "autostart", "enabled": request.Enabled})
	writeJSON(w, http.StatusOK, status)
}
