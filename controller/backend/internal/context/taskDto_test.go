package context

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/Alonza0314/it-system/controller/backend/constant"
)

func TestTaskDtoKeepsRunner(t *testing.T) {
	orig := task{
		id:             7,
		username:       "alice",
		status:         constant.TASK_STATUS_SUCCESS,
		createTime:     1777143861,
		runner:         "itn-r1",
		selectedRunner: "itn-r1",
		pipelines:      []pipeline{{name: "TestRegistration", status: constant.TASK_STATUS_SUCCESS}},
		nfPrList:       []nfPr{{nfName: "amf", pr: 285}},
	}

	raw, err := json.Marshal(orig.toDto())
	if err != nil {
		t.Fatal(err)
	}
	var dto TaskDto
	if err := json.Unmarshal(raw, &dto); err != nil {
		t.Fatal(err)
	}
	var got task
	got.revertDto(dto)
	if got.runner != "itn-r1" || got.selectedRunner != "itn-r1" {
		t.Errorf("runner, selected runner after saving and loading = %q, %q, want %q", got.runner, got.selectedRunner, "itn-r1")
	}
	if cp := got.copy(); cp.runner != "itn-r1" || cp.selectedRunner != "itn-r1" {
		t.Errorf("runner, selected runner of a copy = %q, %q, want %q", cp.runner, cp.selectedRunner, "itn-r1")
	}
}

// History saved before the runner was recorded has no runner field.
func TestTaskDtoWithoutRunner(t *testing.T) {
	var dto TaskDto
	if err := json.Unmarshal([]byte(`{"id":5,"username":"bob","status":"failed","createTime":1777000000,"pipelines":[{"name":"TestRegistration","status":"failed"}],"nfPrList":[{"nfName":"smf","pr":294}]}`), &dto); err != nil {
		t.Fatal(err)
	}
	var old task
	old.revertDto(dto)
	if old.runner != "" || old.selectedRunner != "" || old.id != 5 || len(old.pipelines) != 1 || len(old.nfPrList) != 1 {
		t.Errorf("old history loaded as %+v", old)
	}

	raw, err := json.Marshal(old.toDto())
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(`"runner"`)) || bytes.Contains(raw, []byte(`"selectedRunner"`)) {
		t.Errorf("a task without a runner is saved with one: %s", raw)
	}
}
