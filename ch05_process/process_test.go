// Package process - Test file for Chapter 5: Process Execution
//
// Student: create process.go in this package with the following:
//
//   type ProcessExecutor struct{}
//
//     Implements executor.Executor from ch03_interfaces.
//
//   func NewProcessExecutor() *ProcessExecutor
//
//   func (pe *ProcessExecutor) Execute(ctx context.Context, t *task.Task) error
//     - Runs t.Command with t.Args using os/exec.CommandContext
//     - Captures combined stdout+stderr output into t.Error (so the caller
//       can inspect what the process printed)
//     - Sets t.StartedAt = time.Now() before running
//     - Sets t.FinishedAt = time.Now() after the process exits (always, even on failure)
//     - On success (exit 0): t.Status = task.StatusDone, t.ExitCode = 0, return nil
//     - On non-zero exit: t.Status = task.StatusFailed, t.ExitCode = actual exit code,
//       return an *executor.ExitError wrapping the underlying error
//     - On context deadline exceeded: t.Status = task.StatusFailed,
//       return an *executor.TimeoutError wrapping the underlying error
//     - On context cancelled: t.Status = task.StatusFailed,
//       return an error that indicates cancellation (may wrap context.Canceled)
//
// Dependencies (student must have completed):
//   - ch01_types_and_structs (task package)
//   - ch03_interfaces (executor package, including ExitError and TimeoutError)
package process

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/akolu/gonuts/ch01_types_and_structs"
	"github.com/akolu/gonuts/ch03_interfaces"
)

// ---------------------------------------------------------------------------
// Compile-time interface check
// ---------------------------------------------------------------------------

func TestProcessExecutorImplementsExecutor(t *testing.T) {
	var _ executor.Executor = (*ProcessExecutor)(nil)
}

// ---------------------------------------------------------------------------
// NewProcessExecutor
// ---------------------------------------------------------------------------

func TestNewProcessExecutor(t *testing.T) {
	pe := NewProcessExecutor()
	if pe == nil {
		t.Fatal("NewProcessExecutor() returned nil")
	}
}

// ---------------------------------------------------------------------------
// Successful command execution
// ---------------------------------------------------------------------------

func TestExecuteSuccess(t *testing.T) {
	pe := NewProcessExecutor()
	tk := task.NewTask("echo", "hello")

	err := pe.Execute(context.Background(), tk)
	if err != nil {
		t.Fatalf("Execute() returned unexpected error: %v", err)
	}

	if tk.Status != task.StatusDone {
		t.Errorf("Status = %v, want StatusDone", tk.Status)
	}
	if tk.ExitCode != 0 {
		t.Errorf("ExitCode = %d, want 0", tk.ExitCode)
	}
}

func TestExecuteSetsStartedAt(t *testing.T) {
	pe := NewProcessExecutor()
	tk := task.NewTask("echo", "hello")

	before := time.Now()
	_ = pe.Execute(context.Background(), tk)
	after := time.Now()

	if tk.StartedAt.IsZero() {
		t.Fatal("StartedAt was not set")
	}
	if tk.StartedAt.Before(before) || tk.StartedAt.After(after) {
		t.Errorf("StartedAt %v not between %v and %v", tk.StartedAt, before, after)
	}
}

func TestExecuteSetsFinishedAt(t *testing.T) {
	pe := NewProcessExecutor()
	tk := task.NewTask("echo", "hello")

	_ = pe.Execute(context.Background(), tk)

	if tk.FinishedAt.IsZero() {
		t.Fatal("FinishedAt was not set")
	}
	if tk.FinishedAt.Before(tk.StartedAt) {
		t.Errorf("FinishedAt %v is before StartedAt %v", tk.FinishedAt, tk.StartedAt)
	}
}

func TestExecuteCapturesOutput(t *testing.T) {
	pe := NewProcessExecutor()
	tk := task.NewTask("echo", "hello")

	_ = pe.Execute(context.Background(), tk)

	// The output should be captured somewhere accessible on the task.
	// We expect the student stores combined output in t.Error.
	if tk.Error == "" {
		t.Error("expected captured output in task.Error, got empty string")
	}
	if got := tk.Error; got != "hello\n" {
		t.Errorf("captured output = %q, want %q", got, "hello\n")
	}
}

func TestExecuteCapturesStderr(t *testing.T) {
	pe := NewProcessExecutor()
	// "sh -c" lets us write to stderr explicitly.
	tk := task.NewTask("sh", "-c", "echo errmsg >&2")

	_ = pe.Execute(context.Background(), tk)

	if tk.Error == "" {
		t.Error("expected stderr output captured in task.Error, got empty string")
	}
	if got := tk.Error; got != "errmsg\n" {
		t.Errorf("captured stderr = %q, want %q", got, "errmsg\n")
	}
}

// ---------------------------------------------------------------------------
// Non-zero exit code
// ---------------------------------------------------------------------------

func TestExecuteNonZeroExit(t *testing.T) {
	pe := NewProcessExecutor()
	tk := task.NewTask("false") // exits with code 1

	err := pe.Execute(context.Background(), tk)
	if err == nil {
		t.Fatal("Execute() returned nil error for failing command")
	}

	if tk.Status != task.StatusFailed {
		t.Errorf("Status = %v, want StatusFailed", tk.Status)
	}
	if tk.ExitCode != 1 {
		t.Errorf("ExitCode = %d, want 1", tk.ExitCode)
	}

	var exitErr *executor.ExitError
	if !errors.As(err, &exitErr) {
		t.Errorf("error type = %T, want *executor.ExitError", err)
	}
}

func TestExecuteNonZeroExitSetsFinishedAt(t *testing.T) {
	pe := NewProcessExecutor()
	tk := task.NewTask("false")

	_ = pe.Execute(context.Background(), tk)

	if tk.FinishedAt.IsZero() {
		t.Fatal("FinishedAt not set after failed command")
	}
}

func TestExecuteExitCode2(t *testing.T) {
	pe := NewProcessExecutor()
	tk := task.NewTask("sh", "-c", "exit 2")

	err := pe.Execute(context.Background(), tk)
	if err == nil {
		t.Fatal("Execute() returned nil error for exit code 2")
	}
	if tk.ExitCode != 2 {
		t.Errorf("ExitCode = %d, want 2", tk.ExitCode)
	}

	var exitErr *executor.ExitError
	if !errors.As(err, &exitErr) {
		t.Errorf("error type = %T, want *executor.ExitError", err)
	}
}

// ---------------------------------------------------------------------------
// Context timeout
// ---------------------------------------------------------------------------

func TestExecuteTimeout(t *testing.T) {
	pe := NewProcessExecutor()
	tk := task.NewTask("sleep", "10")

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()
	err := pe.Execute(ctx, tk)
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("Execute() returned nil error for timed-out command")
	}
	if tk.Status != task.StatusFailed {
		t.Errorf("Status = %v, want StatusFailed", tk.Status)
	}

	var timeoutErr *executor.TimeoutError
	if !errors.As(err, &timeoutErr) {
		t.Errorf("error type = %T, want *executor.TimeoutError", err)
	}

	if tk.FinishedAt.IsZero() {
		t.Error("FinishedAt not set after timeout")
	}

	// Should have returned quickly, not after 10 seconds.
	if elapsed > 2*time.Second {
		t.Errorf("Execute took %v, expected ~100ms (context timeout)", elapsed)
	}
}

// ---------------------------------------------------------------------------
// Context cancellation
// ---------------------------------------------------------------------------

func TestExecuteCancelled(t *testing.T) {
	pe := NewProcessExecutor()
	tk := task.NewTask("sleep", "10")

	ctx, cancel := context.WithCancel(context.Background())

	// Cancel after a short delay.
	go func() {
		time.Sleep(100 * time.Millisecond)
		cancel()
	}()

	start := time.Now()
	err := pe.Execute(ctx, tk)
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("Execute() returned nil error for cancelled command")
	}
	if tk.Status != task.StatusFailed {
		t.Errorf("Status = %v, want StatusFailed", tk.Status)
	}
	if tk.FinishedAt.IsZero() {
		t.Error("FinishedAt not set after cancellation")
	}

	// Should have returned quickly, not after 10 seconds.
	if elapsed > 2*time.Second {
		t.Errorf("Execute took %v, expected ~100ms (context cancel)", elapsed)
	}
}

// ---------------------------------------------------------------------------
// Edge cases
// ---------------------------------------------------------------------------

func TestExecuteCommandNotFound(t *testing.T) {
	pe := NewProcessExecutor()
	tk := task.NewTask("nonexistent_command_that_should_not_exist_12345")

	err := pe.Execute(context.Background(), tk)
	if err == nil {
		t.Fatal("Execute() returned nil error for nonexistent command")
	}
	if tk.Status != task.StatusFailed {
		t.Errorf("Status = %v, want StatusFailed", tk.Status)
	}
}

func TestExecuteMultipleTasksSequentially(t *testing.T) {
	pe := NewProcessExecutor()

	// First task succeeds.
	t1 := task.NewTask("echo", "first")
	if err := pe.Execute(context.Background(), t1); err != nil {
		t.Fatalf("first task failed: %v", err)
	}
	if t1.Status != task.StatusDone {
		t.Errorf("first task Status = %v, want StatusDone", t1.Status)
	}

	// Second task fails.
	t2 := task.NewTask("false")
	if err := pe.Execute(context.Background(), t2); err == nil {
		t.Fatal("second task expected error, got nil")
	}
	if t2.Status != task.StatusFailed {
		t.Errorf("second task Status = %v, want StatusFailed", t2.Status)
	}

	// Tasks are independent; first should still be done.
	if t1.Status != task.StatusDone {
		t.Errorf("first task status changed to %v after running second task", t1.Status)
	}
}
