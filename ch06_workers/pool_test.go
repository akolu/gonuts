// Package workers - Test file for Chapter 6: Worker Pool
//
// Student: create pool.go in this package with the following:
//
//   type Pool struct{ ... }
//
//   func NewPool(concurrency int, exec executor.Executor) *Pool
//     - Creates a pool that will run up to `concurrency` tasks in parallel.
//     - The pool uses the provided executor to run each task.
//
//   func (p *Pool) Start(ctx context.Context)
//     - Launches the worker goroutines. Each worker reads tasks from an
//       internal channel and calls exec.Execute(ctx, task).
//     - Workers exit when the context is cancelled or the task channel is closed.
//
//   func (p *Pool) Submit(t *task.Task) error
//     - Sends a task to the pool for execution.
//     - Returns an error if the pool has been stopped.
//
//   func (p *Pool) Results() <-chan *task.Task
//     - Returns a read-only channel that receives each task after execution
//       completes (whether it succeeded or failed).
//
//   func (p *Pool) Wait()
//     - Blocks until all submitted tasks have finished executing.
//
//   func (p *Pool) Stop()
//     - Signals the pool to stop accepting new tasks and drain remaining work.
//     - After Stop(), Submit() must return an error.
//     - Workers finish their current task, then exit.
//
// Dependencies (student must have completed):
//   - ch01_types_and_structs (task package)
//   - ch03_interfaces (executor package)
package workers

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/akolu/gonuts/ch01_types_and_structs"
	"github.com/akolu/gonuts/ch03_interfaces"
)

// ---------------------------------------------------------------------------
// Mock executor helpers
// ---------------------------------------------------------------------------

// sleepExecutor sleeps for a fixed duration, then marks the task done.
type sleepExecutor struct {
	duration time.Duration
}

func (e *sleepExecutor) Execute(ctx context.Context, t *task.Task) error {
	t.StartedAt = time.Now()
	select {
	case <-time.After(e.duration):
		t.Status = task.StatusDone
	case <-ctx.Done():
		t.Status = task.StatusFailed
		t.FinishedAt = time.Now()
		return ctx.Err()
	}
	t.FinishedAt = time.Now()
	return nil
}

// concurrencyTracker tracks the maximum number of concurrent executions.
type concurrencyTracker struct {
	current atomic.Int32
	peak    atomic.Int32
	inner   executor.Executor
}

func (ct *concurrencyTracker) Execute(ctx context.Context, t *task.Task) error {
	cur := ct.current.Add(1)
	for {
		old := ct.peak.Load()
		if cur <= old || ct.peak.CompareAndSwap(old, cur) {
			break
		}
	}
	defer ct.current.Add(-1)
	return ct.inner.Execute(ctx, t)
}

// errorExecutor always returns an error.
type errorExecutor struct{}

func (e *errorExecutor) Execute(_ context.Context, t *task.Task) error {
	t.StartedAt = time.Now()
	t.FinishedAt = time.Now()
	t.Status = task.StatusFailed
	return errors.New("mock error")
}

// noopExecutor does nothing and succeeds instantly.
type noopExecutor struct{}

func (e *noopExecutor) Execute(_ context.Context, t *task.Task) error {
	t.StartedAt = time.Now()
	t.FinishedAt = time.Now()
	t.Status = task.StatusDone
	return nil
}

// makeTasks creates n tasks with command "echo" and a unique arg.
func makeTasks(n int) []*task.Task {
	tasks := make([]*task.Task, n)
	for i := range tasks {
		tasks[i] = task.NewTask("echo", "task")
	}
	return tasks
}

// ---------------------------------------------------------------------------
// Basic lifecycle
// ---------------------------------------------------------------------------

func TestNewPool(t *testing.T) {
	p := NewPool(2, &noopExecutor{})
	if p == nil {
		t.Fatal("NewPool returned nil")
	}
}

func TestStartAndStop(t *testing.T) {
	p := NewPool(2, &noopExecutor{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	p.Start(ctx)
	p.Stop()
	p.Wait()
}

// ---------------------------------------------------------------------------
// Submit and execute tasks
// ---------------------------------------------------------------------------

func TestSubmitAndWait(t *testing.T) {
	p := NewPool(2, &noopExecutor{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	p.Start(ctx)

	tasks := makeTasks(5)
	for _, tk := range tasks {
		if err := p.Submit(tk); err != nil {
			t.Fatalf("Submit() returned error: %v", err)
		}
	}

	p.Stop()
	p.Wait()

	for i, tk := range tasks {
		if tk.Status != task.StatusDone {
			t.Errorf("task[%d] Status = %v, want StatusDone", i, tk.Status)
		}
	}
}

// ---------------------------------------------------------------------------
// Results channel
// ---------------------------------------------------------------------------

func TestResultsChannel(t *testing.T) {
	p := NewPool(2, &noopExecutor{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	p.Start(ctx)

	tasks := makeTasks(5)
	for _, tk := range tasks {
		if err := p.Submit(tk); err != nil {
			t.Fatalf("Submit() returned error: %v", err)
		}
	}

	p.Stop()

	// Collect all results.
	results := make(map[string]*task.Task)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for tk := range p.Results() {
			results[tk.ID] = tk
		}
	}()

	p.Wait()

	// The results channel should eventually close after Wait returns.
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Results() channel not closed after Wait()")
	}

	if len(results) != 5 {
		t.Errorf("got %d results, want 5", len(results))
	}
	for _, tk := range tasks {
		if _, ok := results[tk.ID]; !ok {
			t.Errorf("task %s not found in results", tk.ID)
		}
	}
}

// ---------------------------------------------------------------------------
// Submit after Stop returns error
// ---------------------------------------------------------------------------

func TestSubmitAfterStop(t *testing.T) {
	p := NewPool(2, &noopExecutor{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	p.Start(ctx)
	p.Stop()
	p.Wait()

	err := p.Submit(task.NewTask("echo", "late"))
	if err == nil {
		t.Error("Submit() after Stop() should return an error")
	}
}

// ---------------------------------------------------------------------------
// Concurrency bound
// ---------------------------------------------------------------------------

func TestConcurrencyBound(t *testing.T) {
	exec := &sleepExecutor{duration: 100 * time.Millisecond}
	tracker := &concurrencyTracker{inner: exec}

	const concurrency = 2
	const numTasks = 10

	p := NewPool(concurrency, tracker)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	p.Start(ctx)

	start := time.Now()
	tasks := makeTasks(numTasks)
	for _, tk := range tasks {
		if err := p.Submit(tk); err != nil {
			t.Fatalf("Submit() returned error: %v", err)
		}
	}

	p.Stop()
	p.Wait()
	elapsed := time.Since(start)

	// 10 tasks, 2 at a time, 100ms each = ~500ms total.
	// Allow generous bounds: 400ms - 800ms.
	if elapsed < 400*time.Millisecond {
		t.Errorf("elapsed = %v, too fast — concurrency bound may not be enforced", elapsed)
	}
	if elapsed > 800*time.Millisecond {
		t.Errorf("elapsed = %v, too slow — tasks may be running serially", elapsed)
	}

	// Peak concurrent executions should not exceed the concurrency limit.
	if peak := tracker.peak.Load(); peak > int32(concurrency) {
		t.Errorf("peak concurrency = %d, want <= %d", peak, concurrency)
	}
}

func TestConcurrencyBoundSingleWorker(t *testing.T) {
	exec := &sleepExecutor{duration: 50 * time.Millisecond}
	tracker := &concurrencyTracker{inner: exec}

	p := NewPool(1, tracker)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	p.Start(ctx)

	tasks := makeTasks(4)
	for _, tk := range tasks {
		if err := p.Submit(tk); err != nil {
			t.Fatalf("Submit() returned error: %v", err)
		}
	}

	p.Stop()
	p.Wait()

	if peak := tracker.peak.Load(); peak > 1 {
		t.Errorf("peak concurrency = %d, want 1 for single-worker pool", peak)
	}
}

// ---------------------------------------------------------------------------
// Context cancellation stops workers
// ---------------------------------------------------------------------------

func TestContextCancellation(t *testing.T) {
	exec := &sleepExecutor{duration: 10 * time.Second}
	p := NewPool(2, exec)
	ctx, cancel := context.WithCancel(context.Background())

	p.Start(ctx)

	tasks := makeTasks(5)
	for _, tk := range tasks {
		_ = p.Submit(tk)
	}

	// Cancel after a short delay.
	time.Sleep(50 * time.Millisecond)
	cancel()

	// Wait should return promptly — not block for 10 seconds per task.
	done := make(chan struct{})
	go func() {
		p.Stop()
		p.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("pool did not shut down after context cancellation")
	}
}

// ---------------------------------------------------------------------------
// Error handling — tasks that fail still appear in results
// ---------------------------------------------------------------------------

func TestFailedTasksInResults(t *testing.T) {
	p := NewPool(2, &errorExecutor{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	p.Start(ctx)

	tasks := makeTasks(3)
	for _, tk := range tasks {
		if err := p.Submit(tk); err != nil {
			t.Fatalf("Submit() returned error: %v", err)
		}
	}

	p.Stop()

	results := make(map[string]*task.Task)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for tk := range p.Results() {
			results[tk.ID] = tk
		}
	}()

	p.Wait()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Results() channel not closed after Wait()")
	}

	if len(results) != 3 {
		t.Errorf("got %d results, want 3", len(results))
	}
	for _, tk := range tasks {
		if r, ok := results[tk.ID]; ok {
			if r.Status != task.StatusFailed {
				t.Errorf("task %s Status = %v, want StatusFailed", tk.ID, r.Status)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// No goroutine leaks
// ---------------------------------------------------------------------------

func TestNoGoroutineLeaks(t *testing.T) {
	// Give the runtime a moment to settle; count baseline goroutines.
	runtime.GC()
	time.Sleep(50 * time.Millisecond)
	before := runtime.NumGoroutine()

	exec := &sleepExecutor{duration: 10 * time.Millisecond}
	p := NewPool(4, exec)
	ctx, cancel := context.WithCancel(context.Background())

	p.Start(ctx)

	tasks := makeTasks(20)
	for _, tk := range tasks {
		_ = p.Submit(tk)
	}

	p.Stop()
	p.Wait()
	cancel()

	// Allow goroutines to wind down.
	time.Sleep(100 * time.Millisecond)
	runtime.GC()
	time.Sleep(50 * time.Millisecond)

	after := runtime.NumGoroutine()
	// Allow a small delta for background runtime goroutines.
	if after > before+2 {
		t.Errorf("goroutine leak: before=%d, after=%d (delta=%d)", before, after, after-before)
	}
}

// ---------------------------------------------------------------------------
// Multiple pools are independent
// ---------------------------------------------------------------------------

func TestMultiplePools(t *testing.T) {
	var mu sync.Mutex
	var pool1Count, pool2Count int

	exec1 := executorFunc(func(_ context.Context, tk *task.Task) error {
		mu.Lock()
		pool1Count++
		mu.Unlock()
		tk.Status = task.StatusDone
		tk.StartedAt = time.Now()
		tk.FinishedAt = time.Now()
		return nil
	})

	exec2 := executorFunc(func(_ context.Context, tk *task.Task) error {
		mu.Lock()
		pool2Count++
		mu.Unlock()
		tk.Status = task.StatusDone
		tk.StartedAt = time.Now()
		tk.FinishedAt = time.Now()
		return nil
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	p1 := NewPool(1, exec1)
	p2 := NewPool(1, exec2)
	p1.Start(ctx)
	p2.Start(ctx)

	for _, tk := range makeTasks(3) {
		_ = p1.Submit(tk)
	}
	for _, tk := range makeTasks(5) {
		_ = p2.Submit(tk)
	}

	p1.Stop()
	p2.Stop()
	p1.Wait()
	p2.Wait()

	if pool1Count != 3 {
		t.Errorf("pool1 executed %d tasks, want 3", pool1Count)
	}
	if pool2Count != 5 {
		t.Errorf("pool2 executed %d tasks, want 5", pool2Count)
	}
}

// executorFunc is an adapter to use a plain function as an executor.Executor.
type executorFunc func(ctx context.Context, t *task.Task) error

func (f executorFunc) Execute(ctx context.Context, t *task.Task) error {
	return f(ctx, t)
}
