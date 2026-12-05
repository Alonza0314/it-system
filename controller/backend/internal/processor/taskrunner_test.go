package processor_test

import (
	"testing"

	"github.com/Alonza0314/it-system/controller/backend/constant"
	"github.com/Alonza0314/it-system/controller/backend/internal/processor"
)

// checkRunner checks the runner of task id in every API that lists tasks.
func checkRunner(t *testing.T, p *processor.Processor, id uint64, want string) {
	t.Helper()

	task, errDetail := p.GetTask(id)
	if errDetail != nil {
		t.Fatalf("GetTask(%d): %s", id, errDetail.Detail)
	}
	if task.Runner != want {
		t.Errorf("GetTask(%d).Runner = %q, want %q", id, task.Runner, want)
	}

	tasks, _ := p.GetTasks()
	found := false
	for _, simple := range append(append(tasks.PendingTask, tasks.OngoingTask...), tasks.HistoryTask...) {
		if simple.Id == id {
			found = true
			if simple.Runner != want {
				t.Errorf("GetTasks: task %d runner = %q, want %q", id, simple.Runner, want)
			}
		}
	}
	if !found {
		t.Errorf("GetTasks: task %d not found", id)
	}

	details, _ := p.GetTasksDetail()
	found = false
	for _, detail := range append(append(details.PendingTask, details.OngoingTask...), details.HistoryTask...) {
		if detail.Id == id {
			found = true
			if detail.Runner != want {
				t.Errorf("GetTasksDetail: task %d runner = %q, want %q", id, detail.Runner, want)
			}
		}
	}
	if !found {
		t.Errorf("GetTasksDetail: task %d not found", id)
	}
}

func TestTaskShowsItsRunner(t *testing.T) {
	p := newProcessorWithTestcases(t)
	registerRunner(t, p, "runner-1")
	registerRunner(t, p, "runner-2")
	first := submitTestTask(t, p)
	second := submitTestTask(t, p)

	checkRunner(t, p, first, "")
	checkRunner(t, p, second, "")

	if resp, errDetail := heartbeat(p, "runner-1"); errDetail != nil || resp == nil || resp.Id != first {
		t.Fatalf("Expected runner-1 to get task %d, got resp=%+v err=%+v", first, resp, errDetail)
	}
	if resp, errDetail := heartbeat(p, "runner-2"); errDetail != nil || resp == nil || resp.Id != second {
		t.Fatalf("Expected runner-2 to get task %d, got resp=%+v err=%+v", second, resp, errDetail)
	}
	checkRunner(t, p, first, "runner-1")
	checkRunner(t, p, second, "runner-2")

	// runner-1 finishes its task, and the task of runner-2 is canceled
	for _, name := range []string{constant.TESTCASE_PREPARE_FREE5GC, constant.TESTCASE_FETCH_PRS, constant.TESTCASE_MAKE_NF, "TestRegistration", "TestPaging"} {
		if canceled, errDetail := p.TtestOutput(testOutput(first, name, constant.TASK_STATUS_SUCCESS, false), "runner-1"); errDetail != nil || canceled {
			t.Fatalf("Output %s: canceled=%v err=%+v", name, canceled, errDetail)
		}
	}
	if canceled, errDetail := p.TtestOutput(testOutput(first, constant.TESTCASE_CLEANUP, constant.TASK_STATUS_SUCCESS, true), "runner-1"); errDetail != nil || canceled {
		t.Fatalf("End of task: canceled=%v err=%+v", canceled, errDetail)
	}
	if _, errDetail := p.CancelTask(second); errDetail != nil {
		t.Fatalf("Failed to cancel task %d: %s", second, errDetail.Detail)
	}

	checkRunner(t, p, first, "runner-1")
	checkRunner(t, p, second, "runner-2")
}
