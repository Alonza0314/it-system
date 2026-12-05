package context_test

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Alonza0314/it-system/controller/backend/internal/context"
	"github.com/Alonza0314/it-system/controller/backend/model"
)

func newTestContext(t *testing.T) *context.ItContext {
	t.Helper()

	dir := t.TempDir()
	c := context.NewItContext(filepath.Join(dir, "it.db"), filepath.Join(dir, "log"), 20, 30*time.Second, false, "", time.Hour, nil)
	t.Cleanup(func() {
		if err := context.ReleaseItContext(c); err != nil {
			t.Errorf("Failed to release context: %v", err)
		}
	})

	return c
}

var scheduleTests = []model.Test{{Name: "TestRegistration", Script: "ci-test-it.sh"}}

// A runner takes the first pending task that chose no runner or chose it.
// Tasks that chose another runner keep their place in the queue.
func TestRunnerTakesFirstTaskItMayRun(t *testing.T) {
	c := newTestContext(t)

	ids := make(map[string]uint64)
	for _, task := range []struct{ name, runner string }{
		{"T1", ""},
		{"T2", "r2"},
		{"T3", "r1"},
		{"T4", ""},
	} {
		if err := c.CreateTask(task.name, 1777143861, scheduleTests, nil, task.runner); err != nil {
			t.Fatalf("Failed to create %s: %v", task.name, err)
		}
		pending := c.GetPendingTasks()
		ids[task.name] = pending[len(pending)-1].Id
	}

	for i, step := range []struct{ runner, want string }{
		{"r1", "T1"}, // the first task any runner may take
		{"r2", "T2"}, // chose r2
		{"r3", "T4"}, // T3 chose r1
		{"r3", ""},   // only T3 is left, and it waits for r1
		{"r1", "T3"},
	} {
		task, err := c.GetFirstPendingTaskAndMoveToOngoing(step.runner)
		if err != nil {
			t.Fatalf("Step %d: %v", i+1, err)
		}
		if step.want == "" {
			if task != nil {
				t.Fatalf("Step %d: %s took task %d, want none", i+1, step.runner, task.ID())
			}
			continue
		}
		if task == nil || task.ID() != ids[step.want] {
			t.Fatalf("Step %d: %s took %v, want %s (task %d)", i+1, step.runner, task, step.want, ids[step.want])
		}
		if task.Runner() != step.runner {
			t.Errorf("Step %d: task %s recorded runner %q, want %q", i+1, step.want, task.Runner(), step.runner)
		}
	}

	if pending := c.GetPendingTasks(); len(pending) != 0 {
		t.Errorf("Expected no pending task at the end, got %+v", pending)
	}
	for _, detail := range c.GetOngoingTaskDetails() {
		if detail.Id == ids["T2"] && detail.SelectedRunner != "r2" {
			t.Errorf("T2 selected runner = %q, want %q", detail.SelectedRunner, "r2")
		}
		if detail.Id == ids["T1"] && detail.SelectedRunner != "" {
			t.Errorf("T1 selected runner = %q, want none", detail.SelectedRunner)
		}
	}
}

// Runners that ask for a task at the same time never get the same one, and a
// task that chose a runner goes only to that runner.
func TestRunnersNeverTakeTheSameTask(t *testing.T) {
	c := newTestContext(t)

	const taskCount, runnerCount = 60, 5
	for i := 0; i < taskCount; i++ {
		selected := ""
		if i%3 == 0 {
			selected = fmt.Sprintf("r%d", i%runnerCount)
		}
		if err := c.CreateTask("alice", 1777143861, scheduleTests, nil, selected); err != nil {
			t.Fatalf("Failed to create task %d: %v", i, err)
		}
	}

	var (
		mu    sync.Mutex
		taken = make(map[uint64]string)
		wg    sync.WaitGroup
	)
	for r := 0; r < runnerCount; r++ {
		wg.Add(1)
		go func(runner string) {
			defer wg.Done()
			for {
				task, err := c.GetFirstPendingTaskAndMoveToOngoing(runner)
				if err != nil {
					t.Errorf("%s: %v", runner, err)
					return
				}
				if task == nil {
					return
				}
				if selected := task.SelectedRunner(); selected != "" && selected != runner {
					t.Errorf("%s took task %d, which chose %s", runner, task.ID(), selected)
				}

				mu.Lock()
				if other, ok := taken[task.ID()]; ok {
					t.Errorf("Task %d taken by both %s and %s", task.ID(), other, runner)
				}
				taken[task.ID()] = runner
				mu.Unlock()
			}
		}(fmt.Sprintf("r%d", r))
	}
	wg.Wait()

	if len(taken) != taskCount {
		t.Errorf("%d of %d tasks were taken", len(taken), taskCount)
	}
}
