package store

import (
	"context"
	"testing"

	"github.com/PatchMon/PatchMon/server-source-code/internal/pgtest"
	"github.com/google/uuid"
)

func TestPatchRunRebootRequest(t *testing.T) {
	ctx := context.Background()
	d := pgtest.Open(t)
	s := NewPatchRunsStore(d)
	exec := func(sql string, args ...interface{}) {
		t.Helper()
		if _, err := d.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	hostID := "reboot-" + uuid.NewString()
	exec(`INSERT INTO hosts (id, friendly_name, os_type, os_version, updated_at, api_id, api_key)
		VALUES ($1, $1, 'linux', '1', now(), $1, $1)`, hostID)
	t.Cleanup(func() { exec(`DELETE FROM hosts WHERE id = $1`, hostID) })

	if id, err := s.LatestRebootRequiredRunID(ctx, hostID); err != nil || id != "" {
		t.Fatalf("no runs: id=%q err=%v", id, err)
	}

	runID, err := s.CreateRun(ctx, "", hostID, "job", "patch_all", nil, nil, nil, false, nil, nil, nil, nil, &CreateRunOpts{AutoReboot: true})
	if err != nil {
		t.Fatal(err)
	}
	run, err := s.GetByID(ctx, runID)
	if err != nil || run == nil || !run.AutoReboot {
		t.Fatalf("auto_reboot not stored: run=%+v err=%v", run, err)
	}
	exec(`UPDATE patch_runs SET status = 'completed', reboot_required = true WHERE id = $1`, runID)

	if id, err := s.LatestRebootRequiredRunID(ctx, hostID); err != nil || id != runID {
		t.Fatalf("latest: id=%q err=%v, want %q", id, err, runID)
	}

	if ok, err := s.MarkRebootRequested(ctx, runID, nil); err != nil || !ok {
		t.Fatalf("first request: ok=%v err=%v", ok, err)
	}
	if ok, err := s.MarkRebootRequested(ctx, runID, nil); err != nil || ok {
		t.Fatalf("second request must be refused: ok=%v err=%v", ok, err)
	}
	exec(`UPDATE patch_runs SET reboot_requested_at = NOW() - INTERVAL '11 minutes' WHERE id = $1`, runID)
	if ok, err := s.MarkRebootRequested(ctx, runID, nil); err != nil || !ok {
		t.Fatalf("stale request must be retryable: ok=%v err=%v", ok, err)
	}
	if err := s.ClearRebootRequested(ctx, runID); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.MarkRebootRequested(ctx, runID, nil); err != nil || !ok {
		t.Fatalf("cleared request must be retryable: ok=%v err=%v", ok, err)
	}
}
