package processor_test

import (
	"net/http"
	"testing"

	"github.com/Alonza0314/it-system/controller/backend/constant"
	"github.com/Alonza0314/it-system/controller/backend/internal/processor"
	"github.com/Alonza0314/it-system/controller/backend/model"
)

func submitTaskForRunner(p *processor.Processor, runner string) *model.ErrorDetail {
	_, errDetail := p.SubmitTask(&model.RequestSubmitTask{
		Tests:    []model.Test{{Name: "TestRegistration", Script: "ci-test-it.sh"}},
		NFPrList: []model.NfPr{{NfName: "amf", PR: 285}},
		Runner:   runner,
	}, "alice")

	return errDetail
}

func lastPendingTask(t *testing.T, p *processor.Processor) model.TaskSimple {
	t.Helper()

	tasks, _ := p.GetTasks()
	if len(tasks.PendingTask) == 0 {
		t.Fatal("Expected a pending task")
	}

	return tasks.PendingTask[len(tasks.PendingTask)-1]
}

func expectNoTask(t *testing.T, p *processor.Processor, runner string) {
	t.Helper()

	resp, errDetail := heartbeat(p, runner)
	if errDetail != nil || resp != nil {
		t.Fatalf("Expected %s to get no task, got resp=%+v err=%+v", runner, resp, errDetail)
	}
}

func TestSubmitTaskForRunner(t *testing.T) {
	p := newProcessorWithTestcases(t)
	registerRunner(t, p, "runner-1")
	registerRunner(t, p, "runner-2")

	t.Run("UnknownRunner", func(t *testing.T) {
		errDetail := submitTaskForRunner(p, "runner-9")
		if errDetail == nil || errDetail.HttpStatus != http.StatusBadRequest || errDetail.Detail != "Runner not found: runner-9" {
			t.Fatalf("Expected %d Runner not found, got %+v", http.StatusBadRequest, errDetail)
		}
		if n := pendingTasks(t, p); n != 0 {
			t.Errorf("Expected no task to be created, got %d pending", n)
		}
	})

	t.Run("OnlyTheSelectedRunnerTakesIt", func(t *testing.T) {
		// runner-2 has not sent a heartbeat, so it is offline; a task may
		// still choose it
		if r := runnerState(t, p, "runner-2"); r.Status != constant.RUNNER_STATUS_OFFLINE {
			t.Fatalf("Expected runner-2 to be offline, got %+v", r)
		}
		if errDetail := submitTaskForRunner(p, "runner-2"); errDetail != nil {
			t.Fatalf("Failed to submit a task for an offline runner: %s", errDetail.Detail)
		}
		task := lastPendingTask(t, p)
		if task.SelectedRunner != "runner-2" {
			t.Fatalf("Selected runner = %q, want %q", task.SelectedRunner, "runner-2")
		}

		expectNoTask(t, p, "runner-1")

		resp, errDetail := heartbeat(p, "runner-2")
		if errDetail != nil || resp == nil || resp.Id != task.Id {
			t.Fatalf("Expected runner-2 to get task %d, got resp=%+v err=%+v", task.Id, resp, errDetail)
		}
		detail, _ := p.GetTask(task.Id)
		if detail.Runner != "runner-2" || detail.SelectedRunner != "runner-2" {
			t.Errorf("Expected runner and selected runner runner-2, got %+v", detail)
		}
	})

	t.Run("AnyRunner", func(t *testing.T) {
		if errDetail := submitTaskForRunner(p, ""); errDetail != nil {
			t.Fatalf("Failed to submit: %s", errDetail.Detail)
		}
		task := lastPendingTask(t, p)
		if task.SelectedRunner != "" {
			t.Fatalf("Selected runner = %q, want none", task.SelectedRunner)
		}
		resp, errDetail := heartbeat(p, "runner-1")
		if errDetail != nil || resp == nil || resp.Id != task.Id {
			t.Fatalf("Expected runner-1 to get task %d, got resp=%+v err=%+v", task.Id, resp, errDetail)
		}
	})
}

// A task that chose a runner that is deleted waits; the runner gets it once
// it registers again under the same name.
func TestTaskWaitsForDeletedRunner(t *testing.T) {
	p := newProcessorWithTestcases(t)
	registerRunner(t, p, "runner-1")
	registerRunner(t, p, "runner-2")

	if errDetail := submitTaskForRunner(p, "runner-2"); errDetail != nil {
		t.Fatalf("Failed to submit: %s", errDetail.Detail)
	}
	id := lastPendingTask(t, p).Id

	if _, errDetail := p.DeleteRunner("runner-2"); errDetail != nil {
		t.Fatalf("Failed to delete runner: %s", errDetail.Detail)
	}
	expectNoTask(t, p, "runner-1")
	if n := pendingTasks(t, p); n != 1 {
		t.Fatalf("Expected the task to keep waiting, got %d pending", n)
	}

	registerRunner(t, p, "runner-2")
	resp, errDetail := heartbeat(p, "runner-2")
	if errDetail != nil || resp == nil || resp.Id != id {
		t.Fatalf("Expected runner-2 to get task %d after it registered again, got resp=%+v err=%+v", id, resp, errDetail)
	}
}

func TestRerunTaskOnRunner(t *testing.T) {
	p := newProcessorWithTestcases(t)
	registerRunner(t, p, "runner-1")
	registerRunner(t, p, "runner-2")

	if errDetail := submitTaskForRunner(p, "runner-2"); errDetail != nil {
		t.Fatalf("Failed to submit: %s", errDetail.Detail)
	}
	originalId := lastPendingTask(t, p).Id

	cases := []struct {
		name   string
		runner string
	}{
		{"AnyRunner", ""},
		{"SameRunner", "runner-2"},
		{"OtherRunner", "runner-1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, errDetail := p.RerunTask(originalId, "bob", tc.runner); errDetail != nil {
				t.Fatalf("Failed to re-run: %s", errDetail.Detail)
			}
			task := lastPendingTask(t, p)
			if task.Username != "bob" || task.SelectedRunner != tc.runner {
				t.Errorf("Expected a task of bob for runner %q, got %+v", tc.runner, task)
			}
		})
	}

	t.Run("UnknownRunner", func(t *testing.T) {
		before := pendingTasks(t, p)
		_, errDetail := p.RerunTask(originalId, "bob", "runner-9")
		if errDetail == nil || errDetail.HttpStatus != http.StatusBadRequest {
			t.Fatalf("Expected %d, got %+v", http.StatusBadRequest, errDetail)
		}
		if n := pendingTasks(t, p); n != before {
			t.Errorf("Expected no new task, got %d pending instead of %d", n, before)
		}
	})
}
