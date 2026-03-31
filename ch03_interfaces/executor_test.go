// Package executor - Test file for Chapter 3: Interfaces
//
// Student: create executor.go in this package with the following:
//
//   type Executor interface {
//       Execute(ctx context.Context, t *task.Task) error
//   }
//
//   type Result struct {
//       ExitCode int
//       Output   string
//       Err      error
//   }
//
//   // TaskError wraps an error with a task ID.
//   type TaskError struct {
//       TaskID string
//       Cause  error
//   }
//   func (e *TaskError) Error() string   // e.g. "task <TaskID>: <Cause>"
//   func (e *TaskError) Unwrap() error   // returns Cause
//
//   // TimeoutError indicates a task exceeded its time limit.
//   type TimeoutError struct {
//       TaskError
//       Timeout time.Duration
//   }
//   func (e *TimeoutError) Error() string // e.g. "task <TaskID>: timed out after <Timeout>"
//
//   // ExitError indicates a task exited with a non-zero code.
//   type ExitError struct {
//       TaskError
//       ExitCode int
//   }
//   func (e *ExitError) Error() string // e.g. "task <TaskID>: exit code <ExitCode>"
//
//   // NoopExecutor does nothing; marks the task as done with exit code 0.
//   type NoopExecutor struct{}
//   func (n *NoopExecutor) Execute(ctx context.Context, t *task.Task) error
//
//   // FailExecutor always returns a TaskError.
//   type FailExecutor struct{}
//   func (f *FailExecutor) Execute(ctx context.Context, t *task.Task) error
package executor

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	task "github.com/akolu/gonuts/ch01_types_and_structs"
)

// ---------------------------------------------------------------------------
// Compile-time interface satisfaction checks
// ---------------------------------------------------------------------------

var _ Executor = (*NoopExecutor)(nil)
var _ Executor = (*FailExecutor)(nil)

// ---------------------------------------------------------------------------
// Result struct
// ---------------------------------------------------------------------------

func TestResultFields(t *testing.T) {
	r := Result{
		ExitCode: 1,
		Output:   "some output",
		Err:      fmt.Errorf("bad thing"),
	}
	if r.ExitCode != 1 {
		t.Errorf("ExitCode = %d, want 1", r.ExitCode)
	}
	if r.Output != "some output" {
		t.Errorf("Output = %q, want %q", r.Output, "some output")
	}
	if r.Err == nil || r.Err.Error() != "bad thing" {
		t.Errorf("Err = %v, want 'bad thing'", r.Err)
	}
}

// ---------------------------------------------------------------------------
// TaskError
// ---------------------------------------------------------------------------

func TestTaskErrorMessage(t *testing.T) {
	cause := fmt.Errorf("disk full")
	te := &TaskError{TaskID: "abc-123", Cause: cause}

	msg := te.Error()
	if msg == "" {
		t.Fatal("TaskError.Error() returned empty string")
	}
	// The message should mention the task ID and the cause.
	if !containsAll(msg, "abc-123", "disk full") {
		t.Errorf("TaskError.Error() = %q; want it to contain task ID and cause", msg)
	}
}

func TestTaskErrorUnwrap(t *testing.T) {
	sentinel := fmt.Errorf("sentinel")
	te := &TaskError{TaskID: "t1", Cause: sentinel}

	if !errors.Is(te, sentinel) {
		t.Error("errors.Is(TaskError, sentinel) = false; Unwrap chain should expose Cause")
	}
}

func TestTaskErrorUnwrapNested(t *testing.T) {
	sentinel := fmt.Errorf("root cause")
	inner := fmt.Errorf("wrapped: %w", sentinel)
	te := &TaskError{TaskID: "t2", Cause: inner}

	if !errors.Is(te, sentinel) {
		t.Error("errors.Is should find sentinel through TaskError -> wrapped -> sentinel")
	}
}

// ---------------------------------------------------------------------------
// TimeoutError
// ---------------------------------------------------------------------------

func TestTimeoutErrorMessage(t *testing.T) {
	te := &TimeoutError{
		TaskError: TaskError{TaskID: "t-timeout", Cause: context.DeadlineExceeded},
		Timeout:   30 * time.Second,
	}
	msg := te.Error()
	if msg == "" {
		t.Fatal("TimeoutError.Error() returned empty string")
	}
	if !containsAll(msg, "t-timeout") {
		t.Errorf("TimeoutError.Error() = %q; want it to contain task ID", msg)
	}
}

func TestTimeoutErrorAsExtraction(t *testing.T) {
	inner := &TimeoutError{
		TaskError: TaskError{TaskID: "t-as", Cause: context.DeadlineExceeded},
		Timeout:   5 * time.Second,
	}
	// Wrap in another layer to test errors.As traversal.
	wrapped := fmt.Errorf("execute failed: %w", inner)

	var te *TimeoutError
	if !errors.As(wrapped, &te) {
		t.Fatal("errors.As should extract *TimeoutError from wrapped chain")
	}
	if te.TaskID != "t-as" {
		t.Errorf("extracted TaskID = %q, want %q", te.TaskID, "t-as")
	}
	if te.Timeout != 5*time.Second {
		t.Errorf("extracted Timeout = %v, want %v", te.Timeout, 5*time.Second)
	}
}

func TestTimeoutErrorIsDeadlineExceeded(t *testing.T) {
	te := &TimeoutError{
		TaskError: TaskError{TaskID: "t-dl", Cause: context.DeadlineExceeded},
		Timeout:   10 * time.Second,
	}
	if !errors.Is(te, context.DeadlineExceeded) {
		t.Error("errors.Is(TimeoutError, DeadlineExceeded) should be true via Unwrap")
	}
}

// ---------------------------------------------------------------------------
// ExitError
// ---------------------------------------------------------------------------

func TestExitErrorMessage(t *testing.T) {
	ee := &ExitError{
		TaskError: TaskError{TaskID: "t-exit", Cause: fmt.Errorf("process failed")},
		ExitCode:  42,
	}
	msg := ee.Error()
	if msg == "" {
		t.Fatal("ExitError.Error() returned empty string")
	}
	if !containsAll(msg, "t-exit") {
		t.Errorf("ExitError.Error() = %q; want it to contain task ID", msg)
	}
}

func TestExitErrorAs(t *testing.T) {
	inner := &ExitError{
		TaskError: TaskError{TaskID: "t-exit-as", Cause: fmt.Errorf("fail")},
		ExitCode:  7,
	}
	wrapped := fmt.Errorf("outer: %w", inner)

	var ee *ExitError
	if !errors.As(wrapped, &ee) {
		t.Fatal("errors.As should extract *ExitError from wrapped chain")
	}
	if ee.ExitCode != 7 {
		t.Errorf("ExitCode = %d, want 7", ee.ExitCode)
	}
}

// ---------------------------------------------------------------------------
// NoopExecutor
// ---------------------------------------------------------------------------

func TestNoopExecutor(t *testing.T) {
	exec := &NoopExecutor{}
	tk := task.NewTask("echo", "hello")

	err := exec.Execute(context.Background(), tk)
	if err != nil {
		t.Fatalf("NoopExecutor.Execute() returned error: %v", err)
	}
	if tk.Status != task.StatusDone {
		t.Errorf("Status = %v, want StatusDone", tk.Status)
	}
	if tk.ExitCode != 0 {
		t.Errorf("ExitCode = %d, want 0", tk.ExitCode)
	}
}

// ---------------------------------------------------------------------------
// FailExecutor
// ---------------------------------------------------------------------------

func TestFailExecutor(t *testing.T) {
	exec := &FailExecutor{}
	tk := task.NewTask("bad-cmd")

	err := exec.Execute(context.Background(), tk)
	if err == nil {
		t.Fatal("FailExecutor.Execute() should return an error")
	}

	var te *TaskError
	if !errors.As(err, &te) {
		t.Fatalf("FailExecutor error should be (or wrap) *TaskError, got %T", err)
	}
	if te.TaskID != tk.ID {
		t.Errorf("TaskError.TaskID = %q, want %q", te.TaskID, tk.ID)
	}
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func containsAll(s string, substrings ...string) bool {
	for _, sub := range substrings {
		found := false
		for i := 0; i <= len(s)-len(sub); i++ {
			if s[i:i+len(sub)] == sub {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
