package internal

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/Alonza0314/it-system/controller/backend/constant"
	"github.com/Alonza0314/it-system/controller/backend/internal/processor"
	"github.com/Alonza0314/it-system/controller/backend/logger"
	"github.com/Alonza0314/it-system/controller/backend/model"
	loggergoUtil "github.com/Alonza0314/logger-go/v2/util"

	"github.com/gin-gonic/gin"
)

// newTestBackend returns a backend with every API route and no terminal.
// The router has no recovery, so a handler that panics fails the test.
func newTestBackend(t *testing.T) *backend {
	t.Helper()

	gin.SetMode(gin.TestMode)
	log := logger.NewBackendLogger(loggergoUtil.LEVEL_STRING_ERROR, "", true)
	dir := t.TempDir()
	p := processor.NewProcessor("admin", "admin", filepath.Join(dir, "test.db"), filepath.Join(dir, "log"), "secret", "runner-secret", 10,
		time.Hour, time.Hour, time.Minute, false, "", time.Hour, log)

	b := &backend{
		jwt:           jwt{secret: "secret", expiresIn: time.Hour},
		runnerJwt:     jwt{secret: "runner-secret", expiresIn: time.Hour},
		Processor:     *p,
		BackendLogger: log,
	}
	t.Cleanup(func() {
		if err := processor.ReleaseProcessor(&b.Processor); err != nil {
			t.Errorf("Failed to release processor: %v", err)
		}
	})

	b.router = gin.New()
	addServices(b.router, b)

	return b
}

// runnerPost sends body to a runner API path with the runner's token and the
// user header a runner sends from its config.
func runnerPost(t *testing.T, b *backend, path, token, userHeader string, body any) *httptest.ResponseRecorder {
	t.Helper()

	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("user", userHeader)

	rec := httptest.NewRecorder()
	b.router.ServeHTTP(rec, req)

	return rec
}

func registerTestRunner(t *testing.T, b *backend, name string) string {
	t.Helper()

	resp, errDetail := b.Processor.RegisterRunner(&model.RequestRegisterRunner{Name: name, IP: "10.0.0.1"})
	if errDetail != nil {
		t.Fatalf("RegisterRunner(%s): %s", name, errDetail.Detail)
	}

	return resp.Token
}

func submitTestTask(t *testing.T, b *backend) {
	t.Helper()

	if _, errDetail := b.Processor.SubmitTask(&model.RequestSubmitTask{
		Tests:    []model.Test{{Name: "TestRegistration", Script: "ci-test-it.sh"}},
		NFPrList: []model.NfPr{{NfName: "amf", PR: 1}},
	}, "alice"); errDetail != nil {
		t.Fatalf("Failed to submit task: %s", errDetail.Detail)
	}
}

func pendingTaskCount(t *testing.T, b *backend) int {
	t.Helper()

	tasks, errDetail := b.Processor.GetTasks()
	if errDetail != nil {
		t.Fatalf("Failed to get tasks: %s", errDetail.Detail)
	}

	return len(tasks.PendingTask)
}

// The runner name comes from the runner's token, not from the user header,
// which the runner fills in from its own config.
func TestRunnerNamedByToken(t *testing.T) {
	b := newTestBackend(t)
	if _, errDetail := b.Processor.AddTestcases(&model.RequestAddTestcases{Testcases: []model.Testcase{
		{Name: "TestRegistration", Script: "ci-test-it.sh", Label: "IT"},
	}}); errDetail != nil {
		t.Fatalf("Failed to add testcases: %s", errDetail.Detail)
	}
	token := registerTestRunner(t, b, "runner-1")

	t.Run("HeaderNamesAnotherRunner", func(t *testing.T) {
		submitTestTask(t, b)

		idle := true
		rec := runnerPost(t, b, "/api/run/runner/heartbeat", token, "runner-2", model.RequestRunnerHeartbeat{Idle: &idle})
		if rec.Code != http.StatusOK {
			t.Fatalf("Heartbeat: got %d %s, want %d with a task", rec.Code, rec.Body.String(), http.StatusOK)
		}
		var hb model.ResponseRunnerHeartbeat
		if err := json.Unmarshal(rec.Body.Bytes(), &hb); err != nil || hb.Id == 0 {
			t.Fatalf("Heartbeat response %s: %v", rec.Body.String(), err)
		}

		runners, _ := b.Processor.GetRunners()
		for _, r := range runners.Runners {
			if r.Name == "runner-1" && (r.Status != constant.RUNNER_STATUS_RUNNING || r.OnGoingTask != hb.Id) {
				t.Errorf("Expected runner-1 to run task %d, got %+v", hb.Id, r)
			}
		}
		if task, errDetail := b.Processor.GetTask(hb.Id); errDetail != nil || task.Runner != "runner-1" {
			t.Errorf("Expected task %d to be recorded as run by runner-1, got %+v err=%+v", hb.Id, task, errDetail)
		}

		end := true
		rec = runnerPost(t, b, "/api/run/runner/test-output", token, "runner-2", model.RequestTestOutput{EndFlag: &end, Id: hb.Id})
		if rec.Code != http.StatusNoContent {
			t.Fatalf("End of task: got %d %s, want %d", rec.Code, rec.Body.String(), http.StatusNoContent)
		}
		runners, _ = b.Processor.GetRunners()
		for _, r := range runners.Runners {
			if r.Name == "runner-1" && r.Status != constant.RUNNER_STATUS_IDLE {
				t.Errorf("Expected runner-1 to be idle after the end of its task, got %+v", r)
			}
		}
	})

	t.Run("DeletedRunner", func(t *testing.T) {
		deleted := registerTestRunner(t, b, "runner-2")
		if _, errDetail := b.Processor.DeleteRunner("runner-2"); errDetail != nil {
			t.Fatalf("Failed to delete runner: %s", errDetail.Detail)
		}
		submitTestTask(t, b)

		idle := true
		rec := runnerPost(t, b, "/api/run/runner/heartbeat", deleted, "runner-2", model.RequestRunnerHeartbeat{Idle: &idle})
		if rec.Code != http.StatusForbidden {
			t.Fatalf("Heartbeat of a deleted runner: got %d %s, want %d", rec.Code, rec.Body.String(), http.StatusForbidden)
		}
		if n := pendingTaskCount(t, b); n != 1 {
			t.Errorf("Expected the task to stay pending, got %d pending tasks", n)
		}
	})
}
