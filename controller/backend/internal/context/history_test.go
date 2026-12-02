package context_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Alonza0314/it-system/controller/backend/internal/context"
	"github.com/Alonza0314/it-system/controller/backend/model"
)

// The runner of a finished task is written to the database with the history
// when the controller stops, and read back when it starts.
func TestHistoryKeepsRunnerAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	dbPath, logPath := filepath.Join(dir, "it.db"), filepath.Join(dir, "log")

	first := context.NewItContext(dbPath, logPath, 20, 30*time.Second, false, "", time.Hour, nil)
	if err := first.CreateTask("alice", 1777143861, []model.Test{{Name: "TestRegistration", Script: "ci-test-it.sh"}}, []model.NfPr{{NfName: "amf", PR: 285}}, ""); err != nil {
		t.Fatalf("Failed to create task: %v", err)
	}
	task, err := first.GetFirstPendingTaskAndMoveToOngoing("itn-r2")
	if err != nil || task == nil {
		t.Fatalf("Failed to take the task: task %v, error %v", task, err)
	}
	id := task.ID()
	if err := first.TtestOutputEnd(id); err != nil {
		t.Fatalf("Failed to move task to history: %v", err)
	}
	if err := context.ReleaseItContext(first); err != nil {
		t.Fatalf("Failed to stop: %v", err)
	}

	second := context.NewItContext(dbPath, logPath, 20, 30*time.Second, false, "", time.Hour, nil)
	defer func() {
		if err := context.ReleaseItContext(second); err != nil {
			t.Errorf("Failed to stop: %v", err)
		}
	}()

	for _, detail := range second.GetHistoryTaskDetails() {
		if detail.Id == id {
			if detail.Runner != "itn-r2" {
				t.Errorf("runner after a restart = %q, want %q", detail.Runner, "itn-r2")
			}
			return
		}
	}
	t.Fatalf("Task %d not in the history after a restart", id)
}
