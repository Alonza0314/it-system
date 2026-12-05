package processor_test

import (
	"net/http"
	"testing"

	"github.com/Alonza0314/it-system/controller/backend/constant"
	"github.com/Alonza0314/it-system/controller/backend/internal/processor"
	"github.com/Alonza0314/it-system/controller/backend/model"
)

func newProcessorWithTestcases(t *testing.T) *processor.Processor {
	t.Helper()

	p := newTestProcessor(t)
	if _, errDetail := p.AddTestcases(&model.RequestAddTestcases{Testcases: []model.Testcase{
		{Name: "TestRegistration", Script: "ci-test-it.sh", Label: "IT"},
		{Name: "TestPaging", Script: "ci-test-it.sh", Label: "IT"},
	}}); errDetail != nil {
		t.Fatalf("Failed to add testcases: %s", errDetail.Detail)
	}

	return p
}

func heartbeat(p *processor.Processor, runner string) (*model.ResponseRunnerHeartbeat, *model.ErrorDetail) {
	idle := true
	return p.RunnerHeartbeat(&model.RequestRunnerHeartbeat{Idle: &idle}, runner)
}

func queueSizes(t *testing.T, p *processor.Processor) (pending, ongoing int) {
	t.Helper()

	tasks, errDetail := p.GetTasks()
	if errDetail != nil {
		t.Fatalf("Failed to get tasks: %s", errDetail.Detail)
	}

	return len(tasks.PendingTask), len(tasks.OngoingTask)
}

// A runner deleted on the Runner page keeps a valid token. Its heartbeats
// must not take tasks, or each one would stay running with no runner.
func TestRunnerHeartbeatFromUnregisteredRunner(t *testing.T) {
	p := newProcessorWithTestcases(t)
	registerRunner(t, p, "runner-1")
	id := submitTestTask(t, p)

	t.Run("NeverRegistered", func(t *testing.T) {
		resp, errDetail := heartbeat(p, "runner-9")
		if errDetail == nil || errDetail.HttpStatus != http.StatusForbidden || resp != nil {
			t.Fatalf("Expected %d and no task, got resp=%+v err=%+v", http.StatusForbidden, resp, errDetail)
		}
		if pending, ongoing := queueSizes(t, p); pending != 1 || ongoing != 0 {
			t.Errorf("Expected the task to stay pending, got %d pending and %d ongoing", pending, ongoing)
		}
	})

	t.Run("Deleted", func(t *testing.T) {
		registerRunner(t, p, "runner-2")
		if _, errDetail := p.DeleteRunner("runner-2"); errDetail != nil {
			t.Fatalf("Failed to delete runner: %s", errDetail.Detail)
		}

		// the runner sends each heartbeat up to 3 times
		for try := 1; try <= 3; try++ {
			resp, errDetail := heartbeat(p, "runner-2")
			if errDetail == nil || errDetail.HttpStatus != http.StatusForbidden || resp != nil {
				t.Fatalf("Try %d: expected %d and no task, got resp=%+v err=%+v", try, http.StatusForbidden, resp, errDetail)
			}
		}
		if pending, ongoing := queueSizes(t, p); pending != 1 || ongoing != 0 {
			t.Errorf("Expected the task to stay pending, got %d pending and %d ongoing", pending, ongoing)
		}
	})

	t.Run("RegisteredRunnerGetsTheTask", func(t *testing.T) {
		resp, errDetail := heartbeat(p, "runner-1")
		if errDetail != nil || resp == nil || resp.Id != id {
			t.Fatalf("Expected runner-1 to get task %d, got resp=%+v err=%+v", id, resp, errDetail)
		}
	})
}

// The output of a task whose runner was deleted while it ran is still stored,
// and the end of the task does not fail.
func TestTestOutputOfDeletedRunner(t *testing.T) {
	p := newProcessorWithTestcases(t)
	registerRunner(t, p, "runner-1")
	id := submitTestTask(t, p)

	if resp, errDetail := heartbeat(p, "runner-1"); errDetail != nil || resp == nil || resp.Id != id {
		t.Fatalf("Expected runner-1 to get task %d, got resp=%+v err=%+v", id, resp, errDetail)
	}
	if _, errDetail := p.DeleteRunner("runner-1"); errDetail != nil {
		t.Fatalf("Failed to delete runner: %s", errDetail.Detail)
	}

	for _, name := range []string{constant.TESTCASE_PREPARE_FREE5GC, constant.TESTCASE_FETCH_PRS, constant.TESTCASE_MAKE_NF, "TestRegistration", "TestPaging"} {
		if canceled, errDetail := p.TtestOutput(testOutput(id, name, constant.TASK_STATUS_SUCCESS, false), "runner-1"); errDetail != nil || canceled {
			t.Fatalf("Output %s: canceled=%v err=%+v", name, canceled, errDetail)
		}
	}
	if canceled, errDetail := p.TtestOutput(testOutput(id, constant.TESTCASE_CLEANUP, constant.TASK_STATUS_SUCCESS, true), "runner-1"); errDetail != nil || canceled {
		t.Fatalf("End of task: canceled=%v err=%+v", canceled, errDetail)
	}

	task, errDetail := p.GetTask(id)
	if errDetail != nil || task.Status != constant.TASK_STATUS_SUCCESS {
		t.Errorf("Expected task %d to finish as %q, got %+v err=%+v", id, constant.TASK_STATUS_SUCCESS, task, errDetail)
	}
}
