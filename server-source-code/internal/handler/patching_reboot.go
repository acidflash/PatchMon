package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/PatchMon/PatchMon/server-source-code/internal/middleware"
	"github.com/PatchMon/PatchMon/server-source-code/internal/models"
	"github.com/PatchMon/PatchMon/server-source-code/internal/store"
	"github.com/PatchMon/PatchMon/server-source-code/internal/util"
	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"
)

// rebootDelaySeconds gives the agent time to answer and send a last report before the host goes down.
const rebootDelaySeconds = 60

const auditEventHostReboot = "host_reboot_requested"

// MinRebootAgentVersion is the first agent that understands reboot_host; older agents ignore it.
const MinRebootAgentVersion = "2.1.10"

var minRebootAgentFloor = MinRebootAgentVersion + "-0"

var (
	errRebootAgentOffline   = errors.New("agent is not connected")
	errRebootAlreadyPending = errors.New("a reboot was already requested for this patch run")
	errRebootAgentTooOld    = errors.New("agent is too old to reboot the host")
)

func agentSupportsReboot(agentVersion *string) bool {
	return agentVersion != nil && *agentVersion != "" && util.CompareVersions(*agentVersion, minRebootAgentFloor) >= 0
}

// WithAudit attaches the audit log store used to record reboot requests.
func (h *PatchingHandler) WithAudit(a *store.AuditLogsStore) *PatchingHandler {
	h.audit = a
	return h
}

// requestHostReboot sends reboot_host to the host's agent. With a runID it acts for the run that left
// the host needing a restart: the run is marked first so it reboots its host at most once, and the mark
// is undone if the send fails. With no runID the restart is needed for a reason outside PatchMon; the
// agent ignores a second request while a reboot is already scheduled.
func (h *PatchingHandler) requestHostReboot(ctx context.Context, host *models.Host, runID string, userID *string) error {
	if !agentSupportsReboot(host.AgentVersion) {
		return errRebootAgentTooOld
	}
	if h.registry == nil || !h.registry.IsConnected(host.ApiID) {
		return errRebootAgentOffline
	}
	if runID != "" {
		marked, err := h.patchRuns.MarkRebootRequested(ctx, runID, userID)
		if err != nil {
			return err
		}
		if !marked {
			return errRebootAlreadyPending
		}
	}
	msg, err := json.Marshal(map[string]any{
		"type":          "reboot_host",
		"patch_run_id":  runID,
		"delay_seconds": rebootDelaySeconds,
	})
	if err == nil {
		err = h.registry.SendMessageWithTimeout(host.ApiID, websocket.TextMessage, msg, patchStreamWriteTimeout)
	}
	if err != nil {
		if runID != "" {
			if cErr := h.patchRuns.ClearRebootRequested(context.WithoutCancel(ctx), runID); cErr != nil {
				h.log.Error("patching: failed to clear reboot request after send error", "patch_run_id", runID, "error", cErr)
			}
		}
		return err
	}
	h.log.Info("patching: reboot_host sent", "patch_run_id", runID, "host_id", host.ID, "api_id", host.ApiID)
	return nil
}

// writeRebootResult maps requestHostReboot's outcome to an HTTP response and records it in the audit log.
func (h *PatchingHandler) writeRebootResult(w http.ResponseWriter, r *http.Request, host *models.Host, runID string, err error) {
	userID, _ := r.Context().Value(middleware.UserIDKey).(string)
	if h.audit != nil {
		meta := map[string]any{"host_id": host.ID, "patch_run_id": runID}
		if err != nil {
			meta["error"] = err.Error()
		}
		if aErr := h.audit.Record(r.Context(), newAuditEntry(r, auditEventHostReboot, userID, "", err == nil, meta)); aErr != nil {
			h.log.Error("patching: reboot audit write failed", "host_id", host.ID, "error", aErr)
		}
	}
	switch {
	case err == nil:
		JSON(w, http.StatusOK, map[string]any{"ok": true, "delay_seconds": rebootDelaySeconds})
	case errors.Is(err, errRebootAgentOffline):
		JSON(w, http.StatusConflict, map[string]string{"error": "The agent is not connected, so the host cannot be rebooted now"})
	case errors.Is(err, errRebootAgentTooOld):
		JSON(w, http.StatusConflict, map[string]string{"error": "Update the PatchMon agent on this host to v" + MinRebootAgentVersion + " or later to reboot it from PatchMon"})
	case errors.Is(err, errRebootAlreadyPending):
		JSON(w, http.StatusConflict, map[string]string{"error": "A reboot has already been requested for this run"})
	default:
		h.log.Error("patching: reboot request failed", "host_id", host.ID, "patch_run_id", runID, "error", err)
		JSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to send the reboot to the agent"})
	}
}

func userIDPtr(r *http.Request) *string {
	if userID, _ := r.Context().Value(middleware.UserIDKey).(string); userID != "" {
		return &userID
	}
	return nil
}

// RebootRun handles POST /patching/runs/{id}/reboot: reboot the host of a run that left it needing a restart.
func (h *PatchingHandler) RebootRun(w http.ResponseWriter, r *http.Request) {
	runID := chi.URLParam(r, "id")
	if !isValidPatchUUID(runID) {
		JSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid run ID"})
		return
	}
	run, err := h.patchRuns.GetByID(r.Context(), runID)
	if err != nil || run == nil {
		JSON(w, http.StatusNotFound, map[string]string{"error": "Patch run not found"})
		return
	}
	if run.DryRun || run.RebootRequired == nil || !*run.RebootRequired {
		JSON(w, http.StatusConflict, map[string]string{"error": "This run did not leave the host needing a reboot"})
		return
	}
	host, ok := loadHost(w, r, h.hosts, run.HostID)
	if !ok {
		return
	}
	if host.NeedsReboot == nil || !*host.NeedsReboot {
		JSON(w, http.StatusConflict, map[string]string{"error": "The host no longer needs a reboot"})
		return
	}
	h.writeRebootResult(w, r, host, run.ID, h.requestHostReboot(r.Context(), host, run.ID, userIDPtr(r)))
}

// RebootHost handles POST /patching/hosts/{hostId}/reboot: reboot a host that needs a restart. The request is
// tied to the latest patch run that left the host needing one; when no run did, the host is rebooted on its own.
func (h *PatchingHandler) RebootHost(w http.ResponseWriter, r *http.Request) {
	hostID := chi.URLParam(r, "hostId")
	if !isValidPatchUUID(hostID) {
		JSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid host ID"})
		return
	}
	host, ok := loadHost(w, r, h.hosts, hostID)
	if !ok {
		return
	}
	if host.NeedsReboot == nil || !*host.NeedsReboot {
		JSON(w, http.StatusConflict, map[string]string{"error": "The host does not need a reboot"})
		return
	}
	runID, err := h.patchRuns.LatestRebootRequiredRunID(r.Context(), host.ID)
	if err != nil {
		h.log.Error("patching: failed to find reboot-required run", "host_id", host.ID, "error", err)
		JSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to load patch runs"})
		return
	}
	h.writeRebootResult(w, r, host, runID, h.requestHostReboot(r.Context(), host, runID, userIDPtr(r)))
}
