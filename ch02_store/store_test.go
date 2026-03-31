// Package store - Test file for Chapter 2: Store
//
// Student: create store.go in this package with the following:
//
//   type Store struct { ... }   // Must be safe for concurrent use
//
//   func NewStore() *Store
//
//   func (s *Store) Add(t *task.Task) error
//     - Stores the task keyed by ID.
//     - Returns a descriptive error if a task with the same ID already exists.
//
//   func (s *Store) Get(id string) (*task.Task, error)
//     - Returns the task with the given ID.
//     - Returns a descriptive error if not found.
//
//   func (s *Store) List() []*task.Task
//     - Returns all tasks sorted by CreatedAt (earliest first).
//
//   func (s *Store) ListByStatus(status task.Status) []*task.Task
//     - Returns tasks matching the given status, sorted by CreatedAt.
//
//   func (s *Store) Update(t *task.Task) error
//     - Replaces the stored task with matching ID.
//     - Returns a descriptive error if not found.
//
//   func (s *Store) Count() int
//     - Returns the total number of stored tasks.
package store

import (
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	task "github.com/akolu/gonuts/ch01_types_and_structs"
)

// helper: create a task with a controlled CreatedAt for ordering tests.
func newTaskAt(t *testing.T, cmd string, createdAt time.Time) *task.Task {
	t.Helper()
	tk := task.NewTask(cmd)
	tk.CreatedAt = createdAt
	return tk
}

// ---------------------------------------------------------------------------
// NewStore
// ---------------------------------------------------------------------------

func TestNewStore(t *testing.T) {
	s := NewStore()
	if s == nil {
		t.Fatal("NewStore returned nil")
	}
	if s.Count() != 0 {
		t.Errorf("Count() = %d, want 0 for empty store", s.Count())
	}
}

// ---------------------------------------------------------------------------
// Add / Get / Count
// ---------------------------------------------------------------------------

func TestAddAndGet(t *testing.T) {
	s := NewStore()
	tk := task.NewTask("echo", "hello")

	if err := s.Add(tk); err != nil {
		t.Fatalf("Add() returned unexpected error: %v", err)
	}
	if s.Count() != 1 {
		t.Errorf("Count() = %d, want 1", s.Count())
	}

	got, err := s.Get(tk.ID)
	if err != nil {
		t.Fatalf("Get(%q) returned unexpected error: %v", tk.ID, err)
	}
	if got.ID != tk.ID {
		t.Errorf("Get returned task with ID %q, want %q", got.ID, tk.ID)
	}
	if got.Command != "echo" {
		t.Errorf("Get returned task with Command %q, want %q", got.Command, "echo")
	}
}

func TestAddDuplicateReturnsError(t *testing.T) {
	s := NewStore()
	tk := task.NewTask("echo")

	if err := s.Add(tk); err != nil {
		t.Fatalf("first Add() failed: %v", err)
	}
	err := s.Add(tk)
	if err == nil {
		t.Fatal("second Add() with same ID should return an error")
	}
	if !strings.Contains(err.Error(), tk.ID) {
		t.Errorf("error %q should mention the duplicate task ID %q", err.Error(), tk.ID)
	}
}

func TestGetNotFoundReturnsError(t *testing.T) {
	s := NewStore()
	_, err := s.Get("nonexistent-id")
	if err == nil {
		t.Fatal("Get() for missing ID should return an error")
	}
	if !strings.Contains(err.Error(), "nonexistent-id") {
		t.Errorf("error %q should mention the missing ID", err.Error())
	}
}

// ---------------------------------------------------------------------------
// List
// ---------------------------------------------------------------------------

func TestListReturnsSortedByCreatedAt(t *testing.T) {
	s := NewStore()
	now := time.Now()

	t3 := newTaskAt(t, "third", now.Add(2*time.Second))
	t1 := newTaskAt(t, "first", now)
	t2 := newTaskAt(t, "second", now.Add(1*time.Second))

	// Add in non-chronological order.
	for _, tk := range []*task.Task{t3, t1, t2} {
		if err := s.Add(tk); err != nil {
			t.Fatalf("Add() failed: %v", err)
		}
	}

	list := s.List()
	if len(list) != 3 {
		t.Fatalf("List() returned %d tasks, want 3", len(list))
	}
	if !sort.SliceIsSorted(list, func(i, j int) bool {
		return list[i].CreatedAt.Before(list[j].CreatedAt)
	}) {
		t.Error("List() results are not sorted by CreatedAt")
	}
	if list[0].Command != "first" || list[1].Command != "second" || list[2].Command != "third" {
		t.Errorf("unexpected order: %s, %s, %s", list[0].Command, list[1].Command, list[2].Command)
	}
}

func TestListEmptyStore(t *testing.T) {
	s := NewStore()
	list := s.List()
	if list == nil {
		// nil is acceptable for empty
	} else if len(list) != 0 {
		t.Errorf("List() returned %d tasks, want 0", len(list))
	}
}

// ---------------------------------------------------------------------------
// ListByStatus
// ---------------------------------------------------------------------------

func TestListByStatus(t *testing.T) {
	s := NewStore()

	pending1 := task.NewTask("p1")
	pending2 := task.NewTask("p2")
	done1 := task.NewTask("d1")
	done1.Status = task.StatusDone

	for _, tk := range []*task.Task{pending1, pending2, done1} {
		if err := s.Add(tk); err != nil {
			t.Fatalf("Add() failed: %v", err)
		}
	}

	pending := s.ListByStatus(task.StatusPending)
	if len(pending) != 2 {
		t.Errorf("ListByStatus(Pending) returned %d tasks, want 2", len(pending))
	}

	done := s.ListByStatus(task.StatusDone)
	if len(done) != 1 {
		t.Errorf("ListByStatus(Done) returned %d tasks, want 1", len(done))
	}

	running := s.ListByStatus(task.StatusRunning)
	if len(running) != 0 {
		t.Errorf("ListByStatus(Running) returned %d tasks, want 0", len(running))
	}
}

// ---------------------------------------------------------------------------
// Update
// ---------------------------------------------------------------------------

func TestUpdate(t *testing.T) {
	s := NewStore()
	tk := task.NewTask("echo")
	if err := s.Add(tk); err != nil {
		t.Fatalf("Add() failed: %v", err)
	}

	tk.Status = task.StatusDone
	tk.ExitCode = 0
	if err := s.Update(tk); err != nil {
		t.Fatalf("Update() returned unexpected error: %v", err)
	}

	got, err := s.Get(tk.ID)
	if err != nil {
		t.Fatalf("Get() after Update() failed: %v", err)
	}
	if got.Status != task.StatusDone {
		t.Errorf("Status after Update = %v, want StatusDone", got.Status)
	}
}

func TestUpdateNotFoundReturnsError(t *testing.T) {
	s := NewStore()
	tk := task.NewTask("ghost")

	err := s.Update(tk)
	if err == nil {
		t.Fatal("Update() for missing task should return an error")
	}
	if !strings.Contains(err.Error(), tk.ID) {
		t.Errorf("error %q should mention the missing task ID", err.Error())
	}
}

// ---------------------------------------------------------------------------
// Count
// ---------------------------------------------------------------------------

func TestCount(t *testing.T) {
	s := NewStore()
	if s.Count() != 0 {
		t.Errorf("Count() = %d, want 0", s.Count())
	}

	for i := 0; i < 5; i++ {
		if err := s.Add(task.NewTask("cmd")); err != nil {
			t.Fatalf("Add() failed on iteration %d: %v", i, err)
		}
	}
	if s.Count() != 5 {
		t.Errorf("Count() = %d, want 5", s.Count())
	}
}

// ---------------------------------------------------------------------------
// Concurrent safety (run with -race)
// ---------------------------------------------------------------------------

func TestConcurrentAccess(t *testing.T) {
	s := NewStore()
	var wg sync.WaitGroup

	// Seed the store with some tasks.
	seeds := make([]*task.Task, 10)
	for i := range seeds {
		seeds[i] = task.NewTask("seed")
		if err := s.Add(seeds[i]); err != nil {
			t.Fatalf("seeding failed: %v", err)
		}
	}

	// Concurrent Adds.
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = s.Add(task.NewTask("concurrent"))
		}()
	}

	// Concurrent Gets.
	for _, tk := range seeds {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			_, _ = s.Get(id)
		}(tk.ID)
	}

	// Concurrent Lists.
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = s.List()
		}()
	}

	// Concurrent ListByStatus.
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = s.ListByStatus(task.StatusPending)
		}()
	}

	// Concurrent Count.
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = s.Count()
		}()
	}

	wg.Wait()

	// After all goroutines finish, the store should have 10 seeds + 50 concurrent adds.
	if got := s.Count(); got != 60 {
		t.Errorf("Count() after concurrent ops = %d, want 60", got)
	}
}
