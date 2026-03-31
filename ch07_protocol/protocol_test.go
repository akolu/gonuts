// Package protocol - Test file for Chapter 7: JSON Protocol
//
// Student: create protocol.go in this package with the following:
//
//   type Request struct {
//       Type    string   `json:"type"`
//       TaskID  string   `json:"task_id,omitempty"`
//       Command string   `json:"command,omitempty"`
//       Args    []string `json:"args,omitempty"`
//   }
//
//   type Response struct {
//       OK    bool         `json:"ok"`
//       Error string       `json:"error,omitempty"`
//       Task  *task.Task   `json:"task,omitempty"`
//       Tasks []*task.Task `json:"tasks,omitempty"`
//   }
//
// Student must also add JSON support to the task package (ch01):
//   - task.Status must marshal to/from its string representation
//     ("pending", "running", "done", "failed") — not the integer value.
//     Implement json.Marshaler and json.Unmarshaler on Status.
//   - task.Task time fields (CreatedAt, StartedAt, FinishedAt) should
//     serialize as RFC 3339 strings. (time.Time does this by default in
//     encoding/json, but verify with struct tags if needed.)
//   - task.Task JSON field names (add these struct tags to ch01 Task):
//       ID         `json:"id"`
//       Command    `json:"command"`
//       Args       `json:"args,omitempty"`
//       Status     `json:"status"`
//       CreatedAt  `json:"created_at"`
//       StartedAt  `json:"started_at"`
//       FinishedAt `json:"finished_at"`
//       ExitCode   `json:"exit_code"`
//       Error      `json:"error,omitempty"`
//       Output     `json:"output,omitempty"`
//
// Dependencies (student must have completed):
//   - ch01_types_and_structs (task package, with JSON support added)
package protocol

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/akolu/gonuts/ch01_types_and_structs"
)

// ---------------------------------------------------------------------------
// Request JSON serialization
// ---------------------------------------------------------------------------

func TestRequestMarshal(t *testing.T) {
	req := Request{
		Type:    "submit",
		Command: "echo",
		Args:    []string{"hello", "world"},
	}

	data, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("json.Marshal(Request) error: %v", err)
	}

	var m map[string]interface{}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("json.Unmarshal into map error: %v", err)
	}

	if m["type"] != "submit" {
		t.Errorf("type = %v, want %q", m["type"], "submit")
	}
	if m["command"] != "echo" {
		t.Errorf("command = %v, want %q", m["command"], "echo")
	}
	args, ok := m["args"].([]interface{})
	if !ok || len(args) != 2 {
		t.Errorf("args = %v, want [hello world]", m["args"])
	}
}

func TestRequestOmitEmpty(t *testing.T) {
	req := Request{Type: "list"}

	data, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("json.Marshal error: %v", err)
	}

	var m map[string]interface{}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("json.Unmarshal error: %v", err)
	}

	// task_id, command, and args should be omitted when empty.
	if _, ok := m["task_id"]; ok {
		t.Error("task_id should be omitted when empty")
	}
	if _, ok := m["command"]; ok {
		t.Error("command should be omitted when empty")
	}
	if _, ok := m["args"]; ok {
		t.Error("args should be omitted when empty (nil)")
	}
}

func TestRequestNilVsEmptyArgs(t *testing.T) {
	t.Run("nil args omits key", func(t *testing.T) {
		req := Request{Type: "submit", Command: "ls", Args: nil}
		data, err := json.Marshal(req)
		if err != nil {
			t.Fatalf("json.Marshal error: %v", err)
		}
		if strings.Contains(string(data), `"args"`) {
			t.Errorf("nil Args should omit args key, got: %s", data)
		}
	})

	t.Run("empty args serializes as empty array", func(t *testing.T) {
		req := Request{Type: "submit", Command: "ls", Args: []string{}}
		data, err := json.Marshal(req)
		if err != nil {
			t.Fatalf("json.Marshal error: %v", err)
		}
		if !strings.Contains(string(data), `"args":[]`) {
			t.Errorf("empty Args should serialize as [], got: %s", data)
		}
	})
}

func TestRequestUnmarshal(t *testing.T) {
	input := `{"type":"status","task_id":"abc-123"}`
	var req Request
	if err := json.Unmarshal([]byte(input), &req); err != nil {
		t.Fatalf("json.Unmarshal error: %v", err)
	}

	if req.Type != "status" {
		t.Errorf("Type = %q, want %q", req.Type, "status")
	}
	if req.TaskID != "abc-123" {
		t.Errorf("TaskID = %q, want %q", req.TaskID, "abc-123")
	}
}

func TestRequestRoundTrip(t *testing.T) {
	original := Request{
		Type:    "submit",
		TaskID:  "task-42",
		Command: "grep",
		Args:    []string{"-r", "TODO", "."},
	}

	data, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("json.Marshal error: %v", err)
	}

	var decoded Request
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("json.Unmarshal error: %v", err)
	}

	if decoded.Type != original.Type {
		t.Errorf("Type = %q, want %q", decoded.Type, original.Type)
	}
	if decoded.TaskID != original.TaskID {
		t.Errorf("TaskID = %q, want %q", decoded.TaskID, original.TaskID)
	}
	if decoded.Command != original.Command {
		t.Errorf("Command = %q, want %q", decoded.Command, original.Command)
	}
	if len(decoded.Args) != len(original.Args) {
		t.Fatalf("Args length = %d, want %d", len(decoded.Args), len(original.Args))
	}
	for i := range original.Args {
		if decoded.Args[i] != original.Args[i] {
			t.Errorf("Args[%d] = %q, want %q", i, decoded.Args[i], original.Args[i])
		}
	}
}

// ---------------------------------------------------------------------------
// Response JSON serialization
// ---------------------------------------------------------------------------

func TestResponseMarshalOK(t *testing.T) {
	resp := Response{OK: true}
	data, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("json.Marshal error: %v", err)
	}

	var m map[string]interface{}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("json.Unmarshal error: %v", err)
	}

	if m["ok"] != true {
		t.Errorf("ok = %v, want true", m["ok"])
	}
	// error, task, tasks should be omitted.
	if _, ok := m["error"]; ok {
		t.Error("error should be omitted when empty")
	}
	if _, ok := m["task"]; ok {
		t.Error("task should be omitted when nil")
	}
	if _, ok := m["tasks"]; ok {
		t.Error("tasks should be omitted when nil")
	}
}

func TestResponseMarshalWithError(t *testing.T) {
	resp := Response{OK: false, Error: "something went wrong"}
	data, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("json.Marshal error: %v", err)
	}

	var m map[string]interface{}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("json.Unmarshal error: %v", err)
	}

	if m["ok"] != false {
		t.Errorf("ok = %v, want false", m["ok"])
	}
	if m["error"] != "something went wrong" {
		t.Errorf("error = %v, want %q", m["error"], "something went wrong")
	}
}

func TestResponseMarshalWithTask(t *testing.T) {
	tk := task.NewTask("echo", "hello")
	tk.Status = task.StatusDone
	resp := Response{OK: true, Task: tk}

	data, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("json.Marshal error: %v", err)
	}

	var m map[string]interface{}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("json.Unmarshal error: %v", err)
	}

	taskMap, ok := m["task"].(map[string]interface{})
	if !ok {
		t.Fatalf("task field is not a map: %T", m["task"])
	}
	if taskMap["command"] != "echo" {
		t.Errorf("task.command = %v, want %q", taskMap["command"], "echo")
	}
}

func TestResponseMarshalWithTasks(t *testing.T) {
	t1 := task.NewTask("echo", "one")
	t2 := task.NewTask("echo", "two")
	resp := Response{OK: true, Tasks: []*task.Task{t1, t2}}

	data, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("json.Marshal error: %v", err)
	}

	var decoded Response
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("json.Unmarshal error: %v", err)
	}

	if len(decoded.Tasks) != 2 {
		t.Fatalf("Tasks length = %d, want 2", len(decoded.Tasks))
	}
}

// ---------------------------------------------------------------------------
// task.Status custom JSON marshal
// ---------------------------------------------------------------------------

func TestStatusMarshalAsString(t *testing.T) {
	tests := []struct {
		status task.Status
		want   string
	}{
		{task.StatusPending, `"pending"`},
		{task.StatusRunning, `"running"`},
		{task.StatusDone, `"done"`},
		{task.StatusFailed, `"failed"`},
	}
	for _, tt := range tests {
		data, err := json.Marshal(tt.status)
		if err != nil {
			t.Fatalf("json.Marshal(Status(%d)) error: %v", int(tt.status), err)
		}
		if string(data) != tt.want {
			t.Errorf("json.Marshal(Status(%d)) = %s, want %s", int(tt.status), data, tt.want)
		}
	}
}

func TestStatusUnmarshalFromString(t *testing.T) {
	tests := []struct {
		input string
		want  task.Status
	}{
		{`"pending"`, task.StatusPending},
		{`"running"`, task.StatusRunning},
		{`"done"`, task.StatusDone},
		{`"failed"`, task.StatusFailed},
	}
	for _, tt := range tests {
		var s task.Status
		if err := json.Unmarshal([]byte(tt.input), &s); err != nil {
			t.Fatalf("json.Unmarshal(%s) error: %v", tt.input, err)
		}
		if s != tt.want {
			t.Errorf("json.Unmarshal(%s) = %v, want %v", tt.input, s, tt.want)
		}
	}
}

func TestStatusUnmarshalInvalid(t *testing.T) {
	var s task.Status
	err := json.Unmarshal([]byte(`"bogus"`), &s)
	if err == nil {
		t.Error("json.Unmarshal of invalid status should return error")
	}
}

func TestStatusRoundTrip(t *testing.T) {
	for _, s := range []task.Status{task.StatusPending, task.StatusRunning, task.StatusDone, task.StatusFailed} {
		data, err := json.Marshal(s)
		if err != nil {
			t.Fatalf("Marshal error: %v", err)
		}
		var got task.Status
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatalf("Unmarshal error: %v", err)
		}
		if got != s {
			t.Errorf("round-trip: got %v, want %v", got, s)
		}
	}
}

// ---------------------------------------------------------------------------
// Task JSON serialization — status as string, times as RFC 3339
// ---------------------------------------------------------------------------

func TestTaskJSONStatusIsString(t *testing.T) {
	tk := task.NewTask("ls")
	tk.Status = task.StatusDone

	data, err := json.Marshal(tk)
	if err != nil {
		t.Fatalf("json.Marshal(Task) error: %v", err)
	}

	var m map[string]interface{}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("json.Unmarshal error: %v", err)
	}

	statusVal, ok := m["status"]
	if !ok {
		t.Fatal("status field not present in JSON")
	}
	statusStr, ok := statusVal.(string)
	if !ok {
		t.Fatalf("status is %T, want string (got %v)", statusVal, statusVal)
	}
	if statusStr != "done" {
		t.Errorf("status = %q, want %q", statusStr, "done")
	}
}

func TestTaskJSONTimesAreRFC3339(t *testing.T) {
	tk := task.NewTask("ls")
	tk.StartedAt = time.Date(2025, 6, 15, 10, 30, 0, 0, time.UTC)
	tk.FinishedAt = time.Date(2025, 6, 15, 10, 31, 0, 0, time.UTC)

	data, err := json.Marshal(tk)
	if err != nil {
		t.Fatalf("json.Marshal error: %v", err)
	}

	var m map[string]interface{}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("json.Unmarshal error: %v", err)
	}

	// Verify CreatedAt is parseable as RFC 3339.
	if createdStr, ok := m["created_at"].(string); ok {
		if _, err := time.Parse(time.RFC3339, createdStr); err != nil {
			t.Errorf("created_at %q is not valid RFC 3339: %v", createdStr, err)
		}
	}

	// Verify StartedAt is parseable as RFC 3339.
	if startedStr, ok := m["started_at"].(string); ok {
		if _, err := time.Parse(time.RFC3339, startedStr); err != nil {
			t.Errorf("started_at %q is not valid RFC 3339: %v", startedStr, err)
		}
	}
}

func TestTaskJSONRoundTrip(t *testing.T) {
	original := task.NewTask("grep", "-r", "TODO")
	original.Status = task.StatusRunning
	original.StartedAt = time.Now().Truncate(time.Second) // Truncate for clean comparison.

	data, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("json.Marshal error: %v", err)
	}

	var decoded task.Task
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("json.Unmarshal error: %v", err)
	}

	if decoded.ID != original.ID {
		t.Errorf("ID = %q, want %q", decoded.ID, original.ID)
	}
	if decoded.Command != original.Command {
		t.Errorf("Command = %q, want %q", decoded.Command, original.Command)
	}
	if decoded.Status != original.Status {
		t.Errorf("Status = %v, want %v", decoded.Status, original.Status)
	}
	if len(decoded.Args) != len(original.Args) {
		t.Fatalf("Args length = %d, want %d", len(decoded.Args), len(original.Args))
	}
	for i := range original.Args {
		if decoded.Args[i] != original.Args[i] {
			t.Errorf("Args[%d] = %q, want %q", i, decoded.Args[i], original.Args[i])
		}
	}
}

// ---------------------------------------------------------------------------
// Streaming: json.Encoder / json.Decoder
// ---------------------------------------------------------------------------

func TestStreamingRequests(t *testing.T) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)

	requests := []Request{
		{Type: "submit", Command: "echo", Args: []string{"one"}},
		{Type: "status", TaskID: "abc-123"},
		{Type: "list"},
	}

	for _, req := range requests {
		if err := enc.Encode(req); err != nil {
			t.Fatalf("Encode error: %v", err)
		}
	}

	dec := json.NewDecoder(&buf)
	for i, want := range requests {
		var got Request
		if err := dec.Decode(&got); err != nil {
			t.Fatalf("Decode[%d] error: %v", i, err)
		}
		if got.Type != want.Type {
			t.Errorf("request[%d].Type = %q, want %q", i, got.Type, want.Type)
		}
		if got.TaskID != want.TaskID {
			t.Errorf("request[%d].TaskID = %q, want %q", i, got.TaskID, want.TaskID)
		}
		if got.Command != want.Command {
			t.Errorf("request[%d].Command = %q, want %q", i, got.Command, want.Command)
		}
	}

	// No more data.
	var extra Request
	if err := dec.Decode(&extra); err == nil {
		t.Error("expected EOF after all requests decoded")
	}
}

func TestStreamingResponses(t *testing.T) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)

	tk := task.NewTask("echo")
	tk.Status = task.StatusDone

	responses := []Response{
		{OK: true, Task: tk},
		{OK: false, Error: "not found"},
		{OK: true, Tasks: []*task.Task{tk}},
	}

	for _, resp := range responses {
		if err := enc.Encode(resp); err != nil {
			t.Fatalf("Encode error: %v", err)
		}
	}

	dec := json.NewDecoder(&buf)
	for i, want := range responses {
		var got Response
		if err := dec.Decode(&got); err != nil {
			t.Fatalf("Decode[%d] error: %v", i, err)
		}
		if got.OK != want.OK {
			t.Errorf("response[%d].OK = %v, want %v", i, got.OK, want.OK)
		}
		if got.Error != want.Error {
			t.Errorf("response[%d].Error = %q, want %q", i, got.Error, want.Error)
		}
	}
}

// ---------------------------------------------------------------------------
// Unknown fields silently ignored
// ---------------------------------------------------------------------------

func TestUnknownFieldsIgnored(t *testing.T) {
	input := `{"type":"submit","command":"echo","unknown_field":"should be ignored","extra":42}`
	var req Request
	if err := json.Unmarshal([]byte(input), &req); err != nil {
		t.Fatalf("json.Unmarshal with unknown fields error: %v", err)
	}
	if req.Type != "submit" {
		t.Errorf("Type = %q, want %q", req.Type, "submit")
	}
	if req.Command != "echo" {
		t.Errorf("Command = %q, want %q", req.Command, "echo")
	}
}

func TestResponseUnknownFieldsIgnored(t *testing.T) {
	input := `{"ok":true,"extra_field":"ignored"}`
	var resp Response
	if err := json.Unmarshal([]byte(input), &resp); err != nil {
		t.Fatalf("json.Unmarshal with unknown fields error: %v", err)
	}
	if !resp.OK {
		t.Errorf("OK = %v, want true", resp.OK)
	}
}

// ---------------------------------------------------------------------------
// Edge cases
// ---------------------------------------------------------------------------

func TestEmptyRequest(t *testing.T) {
	input := `{}`
	var req Request
	if err := json.Unmarshal([]byte(input), &req); err != nil {
		t.Fatalf("json.Unmarshal error: %v", err)
	}
	if req.Type != "" {
		t.Errorf("Type = %q, want empty string", req.Type)
	}
}

func TestResponseOKFalseIsNotOmitted(t *testing.T) {
	resp := Response{OK: false, Error: "fail"}
	data, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("json.Marshal error: %v", err)
	}

	// "ok":false must be present.
	if !strings.Contains(string(data), `"ok":false`) {
		t.Errorf("ok:false should be present in JSON, got: %s", data)
	}
}
