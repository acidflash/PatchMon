package commands

import (
	"errors"
	"testing"
	"time"
)

func stubHostReboot(t *testing.T) *[]time.Duration {
	t.Helper()
	stubAgentUpdater(t)
	var calls []time.Duration
	prevSchedule, prevPoll, prevLimit, prevClear := scheduleHostReboot, rebootWaitPoll, rebootWaitLimit, rebootClearAfter
	scheduleHostReboot = func(d time.Duration) error { calls = append(calls, d); return nil }
	rebootWaitPoll, rebootWaitLimit, rebootClearAfter = time.Millisecond, time.Second, time.Hour
	t.Cleanup(func() {
		scheduleHostReboot, rebootWaitPoll, rebootWaitLimit, rebootClearAfter = prevSchedule, prevPoll, prevLimit, prevClear
		patchUpdateMu.Lock()
		hostRebootScheduled = false
		patchUpdateMu.Unlock()
	})
	return &calls
}

func TestRebootRunsWhenIdle(t *testing.T) {
	calls := stubHostReboot(t)
	if err := rebootAfterPatchRuns("run-1", time.Minute); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 1 || (*calls)[0] != time.Minute || !hostRebootPending() {
		t.Fatalf("calls=%v pending=%v", *calls, hostRebootPending())
	}
	// A second request while the first is pending does not reboot twice.
	if err := rebootAfterPatchRuns("run-1", time.Minute); err != nil || len(*calls) != 1 {
		t.Fatalf("err=%v calls=%v", err, *calls)
	}
}

func TestRebootWaitsForActivePatchRun(t *testing.T) {
	calls := stubHostReboot(t)
	end, ok := beginPatchRun()
	if !ok {
		t.Fatal("patch run refused")
	}
	done := make(chan error, 1)
	go func() { done <- rebootAfterPatchRuns("run-1", time.Minute) }()
	time.Sleep(20 * time.Millisecond)
	patchUpdateMu.Lock()
	early := hostRebootScheduled
	patchUpdateMu.Unlock()
	if early {
		t.Fatal("reboot scheduled while a patch run was active")
	}
	end()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 1 {
		t.Fatalf("calls=%v", *calls)
	}
}

func TestRebootGivesUpWhenPatchRunNeverEnds(t *testing.T) {
	calls := stubHostReboot(t)
	rebootWaitLimit = 10 * time.Millisecond
	end, _ := beginPatchRun()
	defer end()
	if err := rebootAfterPatchRuns("run-1", time.Minute); err == nil || len(*calls) != 0 {
		t.Fatalf("err=%v calls=%v", err, *calls)
	}
}

func TestRebootFailureAllowsRetry(t *testing.T) {
	stubHostReboot(t)
	scheduleHostReboot = func(time.Duration) error { return errors.New("no shutdown") }
	if err := rebootAfterPatchRuns("run-1", time.Minute); err == nil {
		t.Fatal("expected error")
	}
	if hostRebootPending() {
		t.Fatal("failed reboot left patch runs blocked")
	}
}

func TestPatchRunRefusedWhileRebootScheduled(t *testing.T) {
	stubHostReboot(t)
	if err := rebootAfterPatchRuns("run-1", time.Minute); err != nil {
		t.Fatal(err)
	}
	if end, ok := beginPatchRun(); ok || end != nil {
		t.Fatal("patch run started while a reboot is scheduled")
	}
}

func TestScheduledRebootThatNeverHappensIsCleared(t *testing.T) {
	stubHostReboot(t)
	rebootClearAfter = 5 * time.Millisecond
	if err := rebootAfterPatchRuns("run-1", 0); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for hostRebootPending() {
		if time.Now().After(deadline) {
			t.Fatal("reboot flag never cleared")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestDeferredAgentUpdateWaitsForReboot(t *testing.T) {
	calls := stubHostReboot(t)
	updates := stubAgentUpdater(t)
	end, _ := beginPatchRun()
	if deferred, _ := updateAgentUnlessPatching(); !deferred {
		t.Fatal("update not deferred")
	}
	done := make(chan error, 1)
	go func() { done <- rebootAfterPatchRuns("run-1", time.Minute) }()
	deadline := time.Now().Add(time.Second)
	for {
		patchUpdateMu.Lock()
		waiting := rebootsWaiting
		patchUpdateMu.Unlock()
		if waiting > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("reboot never started waiting")
		}
		time.Sleep(time.Millisecond)
	}
	end()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if *updates != 0 || len(*calls) != 1 {
		t.Fatalf("agent update ran before the reboot: updates=%d reboots=%v", *updates, *calls)
	}
}
