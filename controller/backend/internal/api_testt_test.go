package internal

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Alonza0314/it-system/controller/backend/model"
)

// userRequest sends a request to a user API with the admin's token.
func userRequest(t *testing.T, b *backend, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()

	login, errDetail := b.Processor.Login(&model.RequestLogin{Username: "admin", Password: "admin"})
	if errDetail != nil {
		t.Fatalf("Login: %s", errDetail.Detail)
	}

	var reader *bytes.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+login.Token)
	req.Header.Set("user", "admin")

	rec := httptest.NewRecorder()
	b.router.ServeHTTP(rec, req)

	return rec
}

// The runner a task chose goes through the JSON of the task APIs and the
// query of a re-run.
func TestSelectRunnerOverHTTP(t *testing.T) {
	b := newTestBackend(t)
	if _, errDetail := b.Processor.AddTestcases(&model.RequestAddTestcases{Testcases: []model.Testcase{
		{Name: "TestRegistration", Script: "ci-test-it.sh", Label: "IT"},
	}}); errDetail != nil {
		t.Fatalf("Failed to add testcases: %s", errDetail.Detail)
	}
	registerTestRunner(t, b, "runner-1")
	registerTestRunner(t, b, "runner-2")

	rec := userRequest(t, b, http.MethodPost, "/api/test/task", map[string]any{
		"tests":    []map[string]string{{"name": "TestRegistration", "script": "ci-test-it.sh"}},
		"nfPrList": []map[string]any{{"nfName": "amf", "pr": 285}},
		"runner":   "runner-2",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("Submit: got %d %s", rec.Code, rec.Body.String())
	}

	tasks, _ := b.Processor.GetTasks()
	if len(tasks.PendingTask) != 1 {
		t.Fatalf("Expected 1 pending task, got %+v", tasks)
	}
	id := tasks.PendingTask[0].Id

	checkSelected := func(path, want string) {
		t.Helper()

		rec := userRequest(t, b, http.MethodGet, path, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: got %d %s", path, rec.Code, rec.Body.String())
		}
		var task struct {
			SelectedRunner *string `json:"selectedRunner"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &task); err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		got := ""
		if task.SelectedRunner != nil {
			got = *task.SelectedRunner
		}
		if got != want {
			t.Errorf("GET %s: selectedRunner = %q, want %q (body %s)", path, got, want, rec.Body.String())
		}
	}
	checkSelected(fmt.Sprintf("/api/test/task?id=%d", id), "runner-2")

	rec = userRequest(t, b, http.MethodPost, fmt.Sprintf("/api/test/task/rerun?id=%d&runner=runner-1", id), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("Re-run on runner-1: got %d %s", rec.Code, rec.Body.String())
	}
	rec = userRequest(t, b, http.MethodPost, fmt.Sprintf("/api/test/task/rerun?id=%d", id), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("Re-run on any runner: got %d %s", rec.Code, rec.Body.String())
	}
	rec = userRequest(t, b, http.MethodPost, fmt.Sprintf("/api/test/task/rerun?id=%d&runner=runner-9", id), nil)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("Re-run on an unknown runner: got %d %s, want %d", rec.Code, rec.Body.String(), http.StatusBadRequest)
	}

	tasks, _ = b.Processor.GetTasks()
	if len(tasks.PendingTask) != 3 {
		t.Fatalf("Expected 3 pending tasks, got %+v", tasks)
	}
	checkSelected(fmt.Sprintf("/api/test/task?id=%d", tasks.PendingTask[1].Id), "runner-1")
	checkSelected(fmt.Sprintf("/api/test/task?id=%d", tasks.PendingTask[2].Id), "")
}
