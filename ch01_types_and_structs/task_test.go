// Package task - Test file for Chapter 1: Types and Structs
//
// Student: create task.go in this package with the following:
//
//   type Status int
//     Constants via iota (starting at 0):
//       StatusPending, StatusRunning, StatusDone, StatusFailed
//     Method: func (s Status) String() string
//       Returns "pending", "running", "done", "failed", or "unknown" for out-of-range values.
//
//   type Task struct {
//       ID         string
//       Command    string
//       Args       []string
//       Status     Status
//       CreatedAt  time.Time
//       StartedAt  time.Time
//       FinishedAt time.Time
//       ExitCode   int
//       Error      string    // error description (why it failed)
//       Output     string    // captured stdout+stderr from execution
//   }
//
//   func NewTask(command string, args ...string) *Task
//     - Generates a UUID-format ID (xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx)
//     - Sets Status to StatusPending
//     - Sets CreatedAt to time.Now()
//
//   func (t *Task) Duration() time.Duration
//     - Returns 0 if StartedAt is zero
//     - Returns FinishedAt - StartedAt if both are set
//     - Returns time.Since(StartedAt) if running (FinishedAt is zero)
package task

import (
	"fmt"
	"regexp"
	"testing"
	"time"
)

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// ---------------------------------------------------------------------------
// Status constants
// ---------------------------------------------------------------------------

func TestStatusConstants(t *testing.T) {
	tests := []struct {
		status Status
		want   int
	}{
		{StatusPending, 0},
		{StatusRunning, 1},
		{StatusDone, 2},
		{StatusFailed, 3},
	}
	for _, tt := range tests {
		if int(tt.status) != tt.want {
			t.Errorf("expected %d, got %d", tt.want, int(tt.status))
		}
	}
}

// ---------------------------------------------------------------------------
// Status.String (fmt.Stringer)
// ---------------------------------------------------------------------------

func TestStatusString(t *testing.T) {
	tests := []struct {
		status Status
		want   string
	}{
		{StatusPending, "pending"},
		{StatusRunning, "running"},
		{StatusDone, "done"},
		{StatusFailed, "failed"},
		{Status(99), "unknown"},
		{Status(-1), "unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			got := tt.status.String()
			if got != tt.want {
				t.Errorf("Status(%d).String() = %q, want %q", int(tt.status), got, tt.want)
			}
		})
	}
}

func TestStatusImplementsStringer(t *testing.T) {
	// Compile-time check that Status satisfies fmt.Stringer.
	var _ fmt.Stringer = StatusPending
}

// ---------------------------------------------------------------------------
// Zero value
// ---------------------------------------------------------------------------

func TestTaskZeroValueHasPendingStatus(t *testing.T) {
	var tk Task
	if tk.Status != StatusPending {
		t.Errorf("zero-value Task.Status = %v, want StatusPending (0)", tk.Status)
	}
}

// ---------------------------------------------------------------------------
// NewTask
// ---------------------------------------------------------------------------

func TestNewTask(t *testing.T) {
	before := time.Now()
	tk := NewTask("echo", "hello", "world")
	after := time.Now()

	if tk == nil {
		t.Fatal("NewTask returned nil")
	}
	if !uuidRe.MatchString(tk.ID) {
		t.Errorf("ID %q does not match UUID format", tk.ID)
	}
	if tk.Command != "echo" {
		t.Errorf("Command = %q, want %q", tk.Command, "echo")
	}
	if len(tk.Args) != 2 || tk.Args[0] != "hello" || tk.Args[1] != "world" {
		t.Errorf("Args = %v, want [hello world]", tk.Args)
	}
	if tk.Status != StatusPending {
		t.Errorf("Status = %v, want StatusPending", tk.Status)
	}
	if tk.CreatedAt.Before(before) || tk.CreatedAt.After(after) {
		t.Errorf("CreatedAt %v not between %v and %v", tk.CreatedAt, before, after)
	}
}

func TestNewTaskNoArgs(t *testing.T) {
	tk := NewTask("ls")
	if tk == nil {
		t.Fatal("NewTask returned nil")
	}
	if tk.Command != "ls" {
		t.Errorf("Command = %q, want %q", tk.Command, "ls")
	}
	if tk.Args == nil {
		// nil is acceptable, but if non-nil it should be empty
	} else if len(tk.Args) != 0 {
		t.Errorf("Args = %v, want empty", tk.Args)
	}
}

func TestNewTaskUniqueIDs(t *testing.T) {
	ids := make(map[string]bool)
	for i := 0; i < 100; i++ {
		tk := NewTask("cmd")
		if ids[tk.ID] {
			t.Fatalf("duplicate ID %q on iteration %d", tk.ID, i)
		}
		ids[tk.ID] = true
	}
}

// ---------------------------------------------------------------------------
// Duration
// ---------------------------------------------------------------------------

func TestDuration(t *testing.T) {
	t.Run("not started returns zero", func(t *testing.T) {
		tk := NewTask("cmd")
		if d := tk.Duration(); d != 0 {
			t.Errorf("Duration() = %v, want 0", d)
		}
	})

	t.Run("finished task returns elapsed", func(t *testing.T) {
		tk := NewTask("cmd")
		tk.StartedAt = time.Now().Add(-5 * time.Second)
		tk.FinishedAt = tk.StartedAt.Add(3 * time.Second)

		d := tk.Duration()
		if d != 3*time.Second {
			t.Errorf("Duration() = %v, want %v", d, 3*time.Second)
		}
	})

	t.Run("running task returns approximate since", func(t *testing.T) {
		tk := NewTask("cmd")
		tk.Status = StatusRunning
		tk.StartedAt = time.Now().Add(-2 * time.Second)

		d := tk.Duration()
		// Should be approximately 2 seconds, allow generous tolerance.
		if d < 1*time.Second || d > 4*time.Second {
			t.Errorf("Duration() = %v, want ~2s", d)
		}
	})
}
