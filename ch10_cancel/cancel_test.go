// Package cancel - Test file for Chapter 10: Cancellation Manager
//
// Student: create cancel.go in this package with the following:
//
//   type Manager struct { ... }
//     A concurrency-safe registry mapping task IDs to their cancel functions.
//     All methods must be safe to call from multiple goroutines simultaneously.
//
//   func NewManager() *Manager
//     Creates and returns a new, empty Manager.
//
//   func (m *Manager) Register(taskID string, cancelFn context.CancelFunc)
//     Stores the cancel function for the given task ID.
//     If a cancel function is already registered for this ID, it is replaced.
//
//   func (m *Manager) Cancel(taskID string) error
//     Calls the stored cancel function for the task ID, then removes it
//     from the registry. Returns a non-nil error if the task ID is not found.
//
//   func (m *Manager) Deregister(taskID string)
//     Removes the cancel function for the task ID WITHOUT calling it.
//     This is used for normal task completion (the context is no longer needed).
//     It is safe to call with a task ID that is not registered (no-op).
//
// Your implementation must use a sync.Mutex (or sync.RWMutex) to protect
// the internal map. The race-detector tests below will catch unprotected
// access.
package cancel

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// NewManager
// ---------------------------------------------------------------------------

func TestNewManager(t *testing.T) {
	m := NewManager()
	if m == nil {
		t.Fatal("NewManager() returned nil")
	}
}

// ---------------------------------------------------------------------------
// Register + Cancel: happy path
// ---------------------------------------------------------------------------

func TestRegisterAndCancel(t *testing.T) {
	m := NewManager()

	ctx, cancelFn := context.WithCancel(context.Background())
	m.Register("task-1", cancelFn)

	// Context should still be alive.
	select {
	case <-ctx.Done():
		t.Fatal("context cancelled before Manager.Cancel was called")
	default:
	}

	// Cancel through the manager.
	if err := m.Cancel("task-1"); err != nil {
		t.Fatalf("Cancel returned unexpected error: %v", err)
	}

	// Context should now be done.
	select {
	case <-ctx.Done():
		// expected
	case <-time.After(time.Second):
		t.Fatal("context was not cancelled after Manager.Cancel")
	}
}

// ---------------------------------------------------------------------------
// Cancel non-existent ID → error
// ---------------------------------------------------------------------------

func TestCancelNotFound(t *testing.T) {
	m := NewManager()

	err := m.Cancel("does-not-exist")
	if err == nil {
		t.Fatal("Cancel of non-existent ID should return an error")
	}
}

// ---------------------------------------------------------------------------
// Cancel already-deregistered ID → error
// ---------------------------------------------------------------------------

func TestCancelAfterDeregister(t *testing.T) {
	m := NewManager()

	_, cancelFn := context.WithCancel(context.Background())
	m.Register("task-2", cancelFn)
	m.Deregister("task-2")

	err := m.Cancel("task-2")
	if err == nil {
		t.Fatal("Cancel after Deregister should return an error")
	}
}

// ---------------------------------------------------------------------------
// Double cancel → error on second call
// ---------------------------------------------------------------------------

func TestDoubleCancelReturnsError(t *testing.T) {
	m := NewManager()

	_, cancelFn := context.WithCancel(context.Background())
	m.Register("task-3", cancelFn)

	if err := m.Cancel("task-3"); err != nil {
		t.Fatalf("first Cancel failed: %v", err)
	}

	// Second cancel should fail because the entry was removed.
	err := m.Cancel("task-3")
	if err == nil {
		t.Fatal("second Cancel should return an error (entry removed after first Cancel)")
	}
}

// ---------------------------------------------------------------------------
// Deregister does NOT call the cancel function
// ---------------------------------------------------------------------------

func TestDeregisterDoesNotCancel(t *testing.T) {
	m := NewManager()

	ctx, cancelFn := context.WithCancel(context.Background())
	m.Register("task-4", cancelFn)

	m.Deregister("task-4")

	// The context should still be alive — Deregister must NOT call cancelFn.
	select {
	case <-ctx.Done():
		t.Fatal("Deregister should not call the cancel function")
	default:
		// expected
	}
}

// ---------------------------------------------------------------------------
// Deregister on unknown ID is a no-op (no panic)
// ---------------------------------------------------------------------------

func TestDeregisterUnknownIsNoop(t *testing.T) {
	m := NewManager()
	// Should not panic.
	m.Deregister("nonexistent")
}

// ---------------------------------------------------------------------------
// Register replaces an existing entry
// ---------------------------------------------------------------------------

func TestRegisterReplacesExisting(t *testing.T) {
	m := NewManager()

	ctx1, cancel1 := context.WithCancel(context.Background())
	ctx2, cancel2 := context.WithCancel(context.Background())

	m.Register("task-5", cancel1)
	m.Register("task-5", cancel2) // overwrite

	if err := m.Cancel("task-5"); err != nil {
		t.Fatalf("Cancel returned error: %v", err)
	}

	// The second cancel function (cancel2) should have been called.
	select {
	case <-ctx2.Done():
		// expected
	case <-time.After(time.Second):
		t.Fatal("expected ctx2 to be cancelled")
	}

	// ctx1 should NOT have been cancelled by Manager.Cancel (it stored cancel2).
	select {
	case <-ctx1.Done():
		t.Fatal("ctx1 should not have been cancelled — it was replaced")
	default:
		// expected
	}

	// Clean up ctx1 manually to avoid leak.
	cancel1()
}

// ---------------------------------------------------------------------------
// Multiple independent tasks
// ---------------------------------------------------------------------------

func TestMultipleTasks(t *testing.T) {
	m := NewManager()

	contexts := make([]context.Context, 5)
	cancels := make([]context.CancelFunc, 5)
	for i := 0; i < 5; i++ {
		contexts[i], cancels[i] = context.WithCancel(context.Background())
		m.Register(fmt.Sprintf("t-%d", i), cancels[i])
	}

	// Cancel only tasks 1 and 3.
	if err := m.Cancel("t-1"); err != nil {
		t.Fatalf("Cancel t-1: %v", err)
	}
	if err := m.Cancel("t-3"); err != nil {
		t.Fatalf("Cancel t-3: %v", err)
	}

	// Verify: 1 and 3 cancelled, 0, 2, 4 still alive.
	for i, ctx := range contexts {
		shouldBeDone := i == 1 || i == 3
		select {
		case <-ctx.Done():
			if !shouldBeDone {
				t.Errorf("task t-%d should NOT be cancelled", i)
			}
		default:
			if shouldBeDone {
				t.Errorf("task t-%d should be cancelled", i)
			}
		}
	}

	// Clean up remaining contexts.
	for i := range cancels {
		cancels[i]()
	}
}

// ---------------------------------------------------------------------------
// Concurrent safety (run with -race)
// ---------------------------------------------------------------------------

func TestConcurrentRegisterAndCancel(t *testing.T) {
	m := NewManager()
	const n = 100

	var wg sync.WaitGroup
	errs := make(chan error, n)

	// Spawn n goroutines, each registering and then cancelling its own task.
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			taskID := fmt.Sprintf("concurrent-%d", id)
			_, cancelFn := context.WithCancel(context.Background())
			m.Register(taskID, cancelFn)
			if err := m.Cancel(taskID); err != nil {
				errs <- fmt.Errorf("Cancel(%q): %w", taskID, err)
			}
		}(i)
	}

	wg.Wait()
	close(errs)

	for err := range errs {
		t.Error(err)
	}
}

func TestConcurrentRegisterDeregister(t *testing.T) {
	m := NewManager()
	const n = 100

	var wg sync.WaitGroup

	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			taskID := fmt.Sprintf("deregister-%d", id)
			_, cancelFn := context.WithCancel(context.Background())
			m.Register(taskID, cancelFn)
			m.Deregister(taskID)
		}(i)
	}

	wg.Wait()
}

func TestConcurrentMixedOperations(t *testing.T) {
	m := NewManager()
	const n = 50

	var wg sync.WaitGroup

	// Pre-register some tasks.
	for i := 0; i < n; i++ {
		_, cancelFn := context.WithCancel(context.Background())
		m.Register(fmt.Sprintf("mixed-%d", i), cancelFn)
	}

	// Concurrently: register new tasks, cancel existing ones, deregister others.
	for i := 0; i < n; i++ {
		wg.Add(3)

		// Register a new task.
		go func(id int) {
			defer wg.Done()
			_, cancelFn := context.WithCancel(context.Background())
			m.Register(fmt.Sprintf("new-%d", id), cancelFn)
		}(i)

		// Cancel an existing task (may fail if already cancelled — that's OK).
		go func(id int) {
			defer wg.Done()
			_ = m.Cancel(fmt.Sprintf("mixed-%d", id))
		}(i)

		// Deregister a new task (may be a no-op).
		go func(id int) {
			defer wg.Done()
			m.Deregister(fmt.Sprintf("new-%d", id))
		}(i)
	}

	wg.Wait()
}

// ---------------------------------------------------------------------------
// Integration: context propagation
// ---------------------------------------------------------------------------

func TestCancelPropagatesViaContext(t *testing.T) {
	m := NewManager()

	ctx, cancelFn := context.WithCancel(context.Background())
	m.Register("propagation-test", cancelFn)

	// Simulate work that watches the context.
	done := make(chan struct{})
	go func() {
		<-ctx.Done()
		close(done)
	}()

	// Cancel via manager.
	if err := m.Cancel("propagation-test"); err != nil {
		t.Fatalf("Cancel returned error: %v", err)
	}

	select {
	case <-done:
		// The goroutine observed the cancellation — correct.
	case <-time.After(2 * time.Second):
		t.Fatal("goroutine did not observe context cancellation within 2s")
	}

	// Verify the context error.
	if !errors.Is(ctx.Err(), context.Canceled) {
		t.Errorf("ctx.Err() = %v, want context.Canceled", ctx.Err())
	}
}
