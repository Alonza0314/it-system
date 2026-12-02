package processor_test

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/Alonza0314/it-system/controller/backend/constant"
	"github.com/Alonza0314/it-system/controller/backend/model"
)

// A test log is written to, and read from, the log directory of its task
// only: the test name must be a single file name.
func TestTestLogStaysInTaskLogDir(t *testing.T) {
	p, logDir := newTestProcessorWithLogDir(t)
	if _, errDetail := p.AddTestcases(&model.RequestAddTestcases{Testcases: []model.Testcase{
		{Name: "TestRegistration", Script: "ci-test-it.sh", Label: "IT"},
		{Name: "TestPaging", Script: "ci-test-it.sh", Label: "IT"},
	}}); errDetail != nil {
		t.Fatalf("Failed to add testcases: %s", errDetail.Detail)
	}
	if _, errDetail := p.RegisterRunner(&model.RequestRegisterRunner{Name: "runner-1", IP: "10.0.0.1"}); errDetail != nil {
		t.Fatalf("Failed to register runner: %s", errDetail.Detail)
	}
	id := submitTestTask(t, p)
	idle := true
	if _, errDetail := p.RunnerHeartbeat(&model.RequestRunnerHeartbeat{Idle: &idle}, "runner-1"); errDetail != nil {
		t.Fatalf("Heartbeat failed: %s", errDetail.Detail)
	}

	// a log file next to the task's log directory
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		t.Fatalf("Failed to create log directory: %v", err)
	}
	outside := filepath.Join(logDir, "outside.log")
	if err := os.WriteFile(outside, []byte("not a log of this task"), 0o644); err != nil {
		t.Fatalf("Failed to write %s: %v", outside, err)
	}

	t.Run("LogOfTheTask", func(t *testing.T) {
		if _, errDetail := p.TtestOutput(testOutput(id, "TestRegistration", constant.TASK_STATUS_SUCCESS, false), "runner-1"); errDetail != nil {
			t.Fatalf("Failed to store test output: %s", errDetail.Detail)
		}
		resp, errDetail := p.GetTestLog(id, "TestRegistration")
		if errDetail != nil {
			t.Fatalf("Failed to get test log: %s", errDetail.Detail)
		}
		if resp.Log != "log of TestRegistration" {
			t.Errorf("Expected the log of TestRegistration, got %q", resp.Log)
		}
	})

	for _, tc := range []struct{ label, name string }{
		{"ParentDirectory", "../outside"},
		{"DotDot", ".."},
		{"Dot", "."},
		{"Slash", "a/b"},
		{"Backslash", `a\b`},
		{"Nul", "a\x00b"},
		{"Empty", ""},
	} {
		t.Run(tc.label, func(t *testing.T) {
			_, errDetail := p.GetTestLog(id, tc.name)
			if errDetail == nil || errDetail.HttpStatus != http.StatusBadRequest || errDetail.Detail != "Invalid test name" {
				t.Errorf("GetTestLog(%q): expected bad request \"Invalid test name\", got %+v", tc.name, errDetail)
			}

			// an empty name means "no output", which TtestOutput skips
			if tc.name == "" {
				return
			}
			_, errDetail = p.TtestOutput(testOutput(id, tc.name, constant.TASK_STATUS_SUCCESS, false), "runner-1")
			if errDetail == nil || errDetail.HttpStatus != http.StatusBadRequest {
				t.Errorf("TtestOutput(%q): expected bad request, got %+v", tc.name, errDetail)
			}
		})
	}

	content, err := os.ReadFile(outside)
	if err != nil || string(content) != "not a log of this task" {
		t.Errorf("Expected %s to be unchanged, got %q, %v", outside, content, err)
	}
}
