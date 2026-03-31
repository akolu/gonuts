// Package middleware - Test file for Chapter 4: Middleware
//
// Student: create middleware.go in this package with the following:
//
//   // ExecutorFunc adapts a plain function to the executor.Executor interface.
//   type ExecutorFunc func(ctx context.Context, t *task.Task) error
//   func (f ExecutorFunc) Execute(ctx context.Context, t *task.Task) error
//
//   // WithLogging wraps an executor to call logFn before and after execution.
//   // Log messages must contain the task ID.
//   func WithLogging(e executor.Executor, logFn func(string)) executor.Executor
//
//   // WithTiming wraps an executor to measure execution duration and report it
//   // via the callback.
//   func WithTiming(e executor.Executor, callback func(taskID string, d time.Duration)) executor.Executor
//
//   // WithRetry wraps an executor to retry failed executions up to maxRetries times.
//   // - Does not retry when the error wraps context.Canceled or context.DeadlineExceeded
//   //   (check the error value with errors.Is, not ctx.Err()).
//   // - Resets task Status to StatusPending between retries.
//   func WithRetry(e executor.Executor, maxRetries int) executor.Executor
package middleware

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	task "github.com/akolu/gonuts/ch01_types_and_structs"
	executor "github.com/akolu/gonuts/ch03_interfaces"
)

// ---------------------------------------------------------------------------
// Compile-time interface satisfaction for ExecutorFunc
// ---------------------------------------------------------------------------

var _ executor.Executor = ExecutorFunc(nil)

// ---------------------------------------------------------------------------
// Mock executor helpers (defined in test file for student convenience)
// ---------------------------------------------------------------------------

// mockExecutor calls fn on every Execute. Useful for controlling behavior.
type mockExecutor struct {
	fn func(ctx context.Context, t *task.Task) error
}

func (m *mockExecutor) Execute(ctx context.Context, t *task.Task) error {
	return m.fn(ctx, t)
}

// countingExecutor fails the first N calls, then succeeds.
type countingExecutor struct {
	mu       sync.Mutex
	calls    int
	failFor  int
	causeErr error
}

func (c *countingExecutor) Execute(ctx context.Context, t *task.Task) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls++
	if c.calls <= c.failFor {
		t.Status = task.StatusFailed
		return c.causeErr
	}
	t.Status = task.StatusDone
	return nil
}

// ---------------------------------------------------------------------------
// ExecutorFunc
// ---------------------------------------------------------------------------

func TestExecutorFunc(t *testing.T) {
	called := false
	fn := ExecutorFunc(func(ctx context.Context, tk *task.Task) error {
		called = true
		tk.Status = task.StatusDone
		return nil
	})

	tk := task.NewTask("echo")
	err := fn.Execute(context.Background(), tk)
	if err != nil {
		t.Fatalf("ExecutorFunc.Execute() returned error: %v", err)
	}
	if !called {
		t.Error("ExecutorFunc did not call the underlying function")
	}
	if tk.Status != task.StatusDone {
		t.Errorf("Status = %v, want StatusDone", tk.Status)
	}
}

// ---------------------------------------------------------------------------
// WithLogging
// ---------------------------------------------------------------------------

func TestWithLogging(t *testing.T) {
	var logs []string
	logFn := func(msg string) {
		logs = append(logs, msg)
	}

	base := &mockExecutor{fn: func(ctx context.Context, tk *task.Task) error {
		tk.Status = task.StatusDone
		return nil
	}}

	wrapped := WithLogging(base, logFn)
	tk := task.NewTask("echo")
	err := wrapped.Execute(context.Background(), tk)
	if err != nil {
		t.Fatalf("WithLogging Execute() returned error: %v", err)
	}

	if len(logs) < 2 {
		t.Fatalf("expected at least 2 log messages (before and after), got %d", len(logs))
	}

	// Both messages should contain the task ID.
	for i, msg := range logs {
		if !strings.Contains(msg, tk.ID) {
			t.Errorf("log message %d = %q; does not contain task ID %q", i, msg, tk.ID)
		}
	}
}

func TestWithLoggingOnError(t *testing.T) {
	var logs []string
	logFn := func(msg string) {
		logs = append(logs, msg)
	}

	base := &mockExecutor{fn: func(ctx context.Context, tk *task.Task) error {
		return &executor.TaskError{TaskID: tk.ID, Cause: errors.New("boom")}
	}}

	wrapped := WithLogging(base, logFn)
	tk := task.NewTask("fail-cmd")
	err := wrapped.Execute(context.Background(), tk)
	if err == nil {
		t.Fatal("expected error from logged executor")
	}

	// Should still get log messages even when the executor fails.
	if len(logs) < 2 {
		t.Errorf("expected at least 2 log messages even on error, got %d", len(logs))
	}
}

// ---------------------------------------------------------------------------
// WithTiming
// ---------------------------------------------------------------------------

func TestWithTiming(t *testing.T) {
	var recordedID string
	var recordedDuration time.Duration

	callback := func(taskID string, d time.Duration) {
		recordedID = taskID
		recordedDuration = d
	}

	base := &mockExecutor{fn: func(ctx context.Context, tk *task.Task) error {
		time.Sleep(50 * time.Millisecond)
		tk.Status = task.StatusDone
		return nil
	}}

	wrapped := WithTiming(base, callback)
	tk := task.NewTask("timed-cmd")
	err := wrapped.Execute(context.Background(), tk)
	if err != nil {
		t.Fatalf("WithTiming Execute() returned error: %v", err)
	}

	if recordedID != tk.ID {
		t.Errorf("callback taskID = %q, want %q", recordedID, tk.ID)
	}
	if recordedDuration < 40*time.Millisecond {
		t.Errorf("callback duration = %v, expected >= 40ms", recordedDuration)
	}
}

func TestWithTimingReportsOnError(t *testing.T) {
	var called bool
	callback := func(taskID string, d time.Duration) {
		called = true
	}

	base := &mockExecutor{fn: func(ctx context.Context, tk *task.Task) error {
		return errors.New("fail")
	}}

	wrapped := WithTiming(base, callback)
	tk := task.NewTask("fail-timed")
	_ = wrapped.Execute(context.Background(), tk)

	if !called {
		t.Error("timing callback should be called even when executor returns an error")
	}
}

// ---------------------------------------------------------------------------
// WithRetry
// ---------------------------------------------------------------------------

func TestWithRetrySucceedsAfterFailures(t *testing.T) {
	ce := &countingExecutor{
		failFor:  2,
		causeErr: errors.New("transient"),
	}

	wrapped := WithRetry(ce, 3)
	tk := task.NewTask("retry-cmd")
	err := wrapped.Execute(context.Background(), tk)
	if err != nil {
		t.Fatalf("WithRetry should succeed after retries, got error: %v", err)
	}
	if ce.calls != 3 {
		t.Errorf("expected 3 total calls (2 failures + 1 success), got %d", ce.calls)
	}
	if tk.Status != task.StatusDone {
		t.Errorf("Status = %v, want StatusDone", tk.Status)
	}
}

func TestWithRetryExhaustsRetries(t *testing.T) {
	ce := &countingExecutor{
		failFor:  10, // Always fail
		causeErr: errors.New("permanent"),
	}

	wrapped := WithRetry(ce, 2)
	tk := task.NewTask("retry-fail")
	err := wrapped.Execute(context.Background(), tk)
	if err == nil {
		t.Fatal("WithRetry should return error when retries exhausted")
	}
	// 1 initial attempt + 2 retries = 3 total calls
	if ce.calls != 3 {
		t.Errorf("expected 3 total calls (1 + 2 retries), got %d", ce.calls)
	}
}

func TestWithRetryResetsStatusBetweenRetries(t *testing.T) {
	var statusesSeen []task.Status
	base := &mockExecutor{fn: func(ctx context.Context, tk *task.Task) error {
		statusesSeen = append(statusesSeen, tk.Status)
		tk.Status = task.StatusFailed
		return errors.New("fail")
	}}

	wrapped := WithRetry(base, 2)
	tk := task.NewTask("status-reset")
	_ = wrapped.Execute(context.Background(), tk)

	// On retries (2nd and 3rd calls), the status should have been reset to Pending.
	for i := 1; i < len(statusesSeen); i++ {
		if statusesSeen[i] != task.StatusPending {
			t.Errorf("on retry %d, status was %v, want StatusPending", i, statusesSeen[i])
		}
	}
}

func TestWithRetryNoRetryOnContextCancel(t *testing.T) {
	calls := 0
	base := &mockExecutor{fn: func(ctx context.Context, tk *task.Task) error {
		calls++
		return context.Canceled
	}}

	wrapped := WithRetry(base, 5)
	tk := task.NewTask("no-retry-cancel")
	err := wrapped.Execute(context.Background(), tk)
	if err == nil {
		t.Fatal("expected error")
	}
	if calls != 1 {
		t.Errorf("expected 1 call (no retries on context.Canceled), got %d", calls)
	}
}

func TestWithRetryNoRetryOnDeadlineExceeded(t *testing.T) {
	calls := 0
	base := &mockExecutor{fn: func(ctx context.Context, tk *task.Task) error {
		calls++
		return context.DeadlineExceeded
	}}

	wrapped := WithRetry(base, 5)
	tk := task.NewTask("no-retry-deadline")
	err := wrapped.Execute(context.Background(), tk)
	if err == nil {
		t.Fatal("expected error")
	}
	if calls != 1 {
		t.Errorf("expected 1 call (no retries on context.DeadlineExceeded), got %d", calls)
	}
}

func TestWithRetrySucceedsFirstTry(t *testing.T) {
	ce := &countingExecutor{
		failFor:  0, // Never fail
		causeErr: nil,
	}

	wrapped := WithRetry(ce, 3)
	tk := task.NewTask("first-try")
	err := wrapped.Execute(context.Background(), tk)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ce.calls != 1 {
		t.Errorf("expected 1 call, got %d", ce.calls)
	}
}

// ---------------------------------------------------------------------------
// Composition
// ---------------------------------------------------------------------------

func TestMiddlewareComposition(t *testing.T) {
	var logs []string
	logFn := func(msg string) {
		logs = append(logs, msg)
	}

	var timingCalled bool
	var timingDuration time.Duration
	timingCb := func(taskID string, d time.Duration) {
		timingCalled = true
		timingDuration = d
	}

	base := &countingExecutor{
		failFor:  1,
		causeErr: errors.New("transient failure"),
	}

	// Compose: logging -> timing -> retry -> base
	composed := WithLogging(WithTiming(WithRetry(base, 3), timingCb), logFn)

	tk := task.NewTask("composed-cmd")
	err := composed.Execute(context.Background(), tk)
	if err != nil {
		t.Fatalf("composed executor returned error: %v", err)
	}

	if len(logs) < 2 {
		t.Errorf("expected at least 2 log messages, got %d", len(logs))
	}
	if !timingCalled {
		t.Error("timing callback was not called")
	}
	if timingDuration <= 0 {
		t.Error("timing duration should be positive")
	}
	if tk.Status != task.StatusDone {
		t.Errorf("Status = %v, want StatusDone", tk.Status)
	}
}

// ---------------------------------------------------------------------------
// Error type preservation through middleware
// ---------------------------------------------------------------------------

func TestErrorTypePreservationThroughMiddleware(t *testing.T) {
	timeoutErr := &executor.TimeoutError{
		TaskError: executor.TaskError{TaskID: "t-preserve", Cause: context.DeadlineExceeded},
		Timeout:   10 * time.Second,
	}

	base := &mockExecutor{fn: func(ctx context.Context, tk *task.Task) error {
		return timeoutErr
	}}

	var logs []string
	logFn := func(msg string) {
		logs = append(logs, msg)
	}

	var timingCalled bool
	timingCb := func(taskID string, d time.Duration) {
		timingCalled = true
	}

	// Wrap in logging and timing -- error types must survive.
	wrapped := WithLogging(WithTiming(base, timingCb), logFn)

	tk := task.NewTask("preserve-err")
	err := wrapped.Execute(context.Background(), tk)
	if err == nil {
		t.Fatal("expected error from wrapped executor")
	}

	var te *executor.TimeoutError
	if !errors.As(err, &te) {
		t.Fatalf("errors.As(*TimeoutError) failed; error type not preserved through middleware (got %T)", err)
	}
	if te.Timeout != 10*time.Second {
		t.Errorf("TimeoutError.Timeout = %v, want 10s", te.Timeout)
	}
	if te.TaskID != "t-preserve" {
		t.Errorf("TimeoutError.TaskID = %q, want %q", te.TaskID, "t-preserve")
	}

	if len(logs) < 2 {
		t.Error("logging middleware should still log even when error occurs")
	}
	if !timingCalled {
		t.Error("timing middleware should still report even when error occurs")
	}
}
