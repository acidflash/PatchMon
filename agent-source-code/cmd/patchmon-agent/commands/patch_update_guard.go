package commands

import (
	"context"
	"errors"
	"sync"
	"time"

	"patchmon-agent/internal/client"
	"patchmon-agent/internal/logutil"
	"patchmon-agent/internal/system"
)

var (
	patchUpdateMu       sync.Mutex
	activePatchRuns     int
	agentUpdateDeferred bool
	agentUpdating       bool
	agentUpdater        = updateAgent
)

const msgAgentUpdating = "Agent update in progress, retry shortly"

// beginPatchRun marks a patch run active, or refuses it while an agent update is running,
// since the update ends the process. The returned func ends the run and applies any agent
// update that arrived meanwhile, after the run's post-patch report.
func beginPatchRun() (end func(), ok bool) {
	patchUpdateMu.Lock()
	if agentUpdating || hostRebootScheduled {
		patchUpdateMu.Unlock()
		return nil, false
	}
	activePatchRuns++
	patchUpdateMu.Unlock()
	return func() {
		patchUpdateMu.Lock()
		activePatchRuns--
		// A reboot waiting for this run goes first: the update would restart the
		// agent and drop it. The update is retried after the host is back.
		apply := activePatchRuns == 0 && agentUpdateDeferred && rebootsWaiting == 0
		if apply {
			agentUpdateDeferred = false
			agentUpdating = true
		}
		patchUpdateMu.Unlock()
		if apply {
			logger.Info("Patch run finished, applying the deferred agent update")
			if err := runAgentUpdate(); err != nil {
				logger.WithError(err).Warn("Deferred agent update failed")
			}
		}
	}, true
}

// updateAgentUnlessPatching updates the agent now, or defers it while a patch run is active.
func updateAgentUnlessPatching() (deferred bool, err error) {
	patchUpdateMu.Lock()
	if activePatchRuns > 0 {
		agentUpdateDeferred = true
		patchUpdateMu.Unlock()
		logger.Info("Deferring agent update until the patch run finishes")
		return true, nil
	}
	agentUpdating = true
	patchUpdateMu.Unlock()
	return false, runAgentUpdate()
}

// runAgentUpdate expects agentUpdating to be set. A successful update exits the process;
// any return means it did not happen, so patch runs are allowed again.
func runAgentUpdate() error {
	err := agentUpdater()
	patchUpdateMu.Lock()
	agentUpdating = false
	patchUpdateMu.Unlock()
	return err
}

func rejectPatchRun(patchRunID, reason string) {
	logger.WithField("patch_run_id", logutil.Sanitize(patchRunID)).Warn("Patch run refused: " + reason)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := client.New(cfgManager, logger).SendPatchOutput(ctx, patchRunID, "failed", "", reason); err != nil {
		logger.WithError(err).Warn("Failed to send patch failed output to server")
	}
}

const (
	msgHostRebooting          = "Host reboot scheduled, retry after the host is back"
	defaultRebootDelaySeconds = 60
	maxRebootDelaySeconds     = 3600
)

var (
	hostRebootScheduled bool
	// rebootsWaiting counts reboot requests waiting for patch runs to end.
	rebootsWaiting     int
	scheduleHostReboot = system.ScheduleReboot
	// rebootClearAfter re-allows patch runs when a scheduled reboot never happened
	// (cancelled with shutdown -c, or the reboot command failed in the background).
	rebootClearAfter = 10 * time.Minute
	// rebootWaitPoll and rebootWaitLimit bound how long a reboot waits for a running patch run.
	rebootWaitPoll  = 2 * time.Second
	rebootWaitLimit = 30 * time.Minute
)

// hostRebootPending reports whether a reboot was scheduled, so new patch runs are refused.
func hostRebootPending() bool {
	patchUpdateMu.Lock()
	defer patchUpdateMu.Unlock()
	return hostRebootScheduled
}

// rebootAfterPatchRuns reboots the host once no patch run or agent update is active.
// The server sends reboot_host from the run's final report, while that run still holds
// its slot, so the reboot waits for the run to end instead of being refused.
func rebootAfterPatchRuns(patchRunID string, delay time.Duration) error {
	deadline := time.Now().Add(rebootWaitLimit)
	patchUpdateMu.Lock()
	rebootsWaiting++
	patchUpdateMu.Unlock()
	defer func() {
		patchUpdateMu.Lock()
		rebootsWaiting--
		patchUpdateMu.Unlock()
	}()
	for {
		patchUpdateMu.Lock()
		if hostRebootScheduled {
			patchUpdateMu.Unlock()
			return nil
		}
		if activePatchRuns == 0 && !agentUpdating {
			hostRebootScheduled = true
			patchUpdateMu.Unlock()
			break
		}
		patchUpdateMu.Unlock()
		if time.Now().After(deadline) {
			return errors.New("patch run or agent update still active, reboot not scheduled")
		}
		time.Sleep(rebootWaitPoll)
	}
	reason := "Rebooting host on server request to finish a patch run"
	if patchRunID == "" {
		reason = "Rebooting host on server request"
	}
	logger.WithFields(map[string]interface{}{
		"patch_run_id":  logutil.Sanitize(patchRunID),
		"delay_seconds": int(delay.Seconds()),
	}).Warn(reason)
	if err := scheduleHostReboot(delay); err != nil {
		clearHostReboot()
		return err
	}
	time.AfterFunc(delay+rebootClearAfter, func() {
		logger.Warn("Scheduled reboot did not happen, allowing patch runs again")
		clearHostReboot()
	})
	return nil
}

func clearHostReboot() {
	patchUpdateMu.Lock()
	hostRebootScheduled = false
	patchUpdateMu.Unlock()
}
