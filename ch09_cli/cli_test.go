// Package cli - Test file for Chapter 9: CLI
//
// Student: create cli.go in this package with the following:
//
//   func NewCLI(socketPath string, stdout io.Writer, stderr io.Writer) *CLI
//     - Creates a CLI that connects to the task server at the given Unix socket.
//     - stdout is used for normal output (results).
//     - stderr is used for error messages and usage text.
//
//   func (c *CLI) Run(args []string) int
//     - Parses args and dispatches to the appropriate subcommand.
//     - Returns an exit code: 0 on success, 1 on runtime error, 2 on usage error.
//     - args does NOT include the program name (i.e., args[0] is the subcommand).
//
//   Subcommands:
//
//     submit <command> [args...]
//       Submits a new task to the server.
//       Prints the assigned task ID to stdout (just the ID, followed by a newline).
//       Returns 0 on success, 1 if the server connection fails.
//
//     status <task-id>
//       Retrieves and prints details of a single task.
//       Output must include the task ID, status, and command on separate lines.
//       Returns 0 on success, 1 on error (e.g., task not found, connection failure).
//
//     list
//       Prints a table of all tasks. The table must have a header line containing
//       at least: ID, STATUS, COMMAND, DURATION (tab- or space-separated).
//       Each task appears on its own line below the header.
//       Returns 0 on success, 1 on error.
//
//     cancel <task-id>
//       Cancels the given task.
//       Prints a confirmation message to stdout that contains the task ID.
//       Returns 0 on success, 1 on error.
//
//   Error handling:
//     - Unknown subcommand: prints usage information to stderr, returns 2.
//     - No arguments: prints usage information to stderr, returns 2.
//     - Missing required arguments (e.g., "submit" with no command): prints
//       usage to stderr, returns 2.
//     - Server connection failure: prints error to stderr, returns 1.
//
// Required imports (your cli.go should use these packages):
//
//   github.com/akolu/gonuts/ch01_types_and_structs  (task types)
//   github.com/akolu/gonuts/ch02_store              (store)
//   github.com/akolu/gonuts/ch03_interfaces          (executor interface)
//   github.com/akolu/gonuts/ch05_process              (process executor)
//   github.com/akolu/gonuts/ch06_workers              (worker pool)
//   github.com/akolu/gonuts/ch07_protocol             (client/server protocol)
//   github.com/akolu/gonuts/ch08_server               (server)
//
// The CLI communicates with the server over a Unix socket using the protocol
// package (ch07). The test starts a real server, so your CLI must be a proper
// client.
package cli

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/akolu/gonuts/ch01_types_and_structs"
	"github.com/akolu/gonuts/ch02_store"
	"github.com/akolu/gonuts/ch03_interfaces"
	"github.com/akolu/gonuts/ch06_workers"
	"github.com/akolu/gonuts/ch08_server"
)

// ---------------------------------------------------------------------------
// NoopExecutor — does nothing, tasks stay pending until the server marks them.
// Used so submit tests don't depend on real process execution.
// ---------------------------------------------------------------------------

type noopExecutor struct{}

func (noopExecutor) Execute(_ context.Context, t *task.Task) error {
	t.Status = task.StatusDone
	t.FinishedAt = time.Now()
	return nil
}

var _ executor.Executor = noopExecutor{}

// ---------------------------------------------------------------------------
// Test helpers
// ---------------------------------------------------------------------------

// startTestServer starts a real server on a Unix socket inside t.TempDir().
// It returns the socket path and a cleanup function.
func startTestServer(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	socketPath := filepath.Join(dir, "test.sock")

	st := store.New()
	pool := workers.NewPool(2, st, noopExecutor{})
	srv := server.New(socketPath, st, pool)

	ctx, cancel := context.WithCancel(context.Background())

	// Wait for the socket to be available before returning.
	ready := make(chan struct{})
	go func() {
		// Small poll: wait until the socket file exists.
		for i := 0; i < 100; i++ {
			if _, err := os.Stat(socketPath); err == nil {
				// Also try to connect to make sure the listener is live.
				conn, err := net.Dial("unix", socketPath)
				if err == nil {
					conn.Close()
					close(ready)
					return
				}
			}
			time.Sleep(10 * time.Millisecond)
		}
		close(ready) // give up after 1 second — tests will fail with a clear error
	}()

	go func() {
		_ = srv.ListenAndServe(ctx)
	}()

	<-ready

	t.Cleanup(func() {
		cancel()
		// Give the server a moment to clean up.
		time.Sleep(50 * time.Millisecond)
	})

	return socketPath
}

var uuidRe = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)

// ---------------------------------------------------------------------------
// NewCLI
// ---------------------------------------------------------------------------

func TestNewCLI(t *testing.T) {
	var stdout, stderr bytes.Buffer
	c := NewCLI("/tmp/nonexistent.sock", &stdout, &stderr)
	if c == nil {
		t.Fatal("NewCLI returned nil")
	}
}

// ---------------------------------------------------------------------------
// Usage / argument errors → exit code 2
// ---------------------------------------------------------------------------

func TestNoArgs(t *testing.T) {
	var stdout, stderr bytes.Buffer
	c := NewCLI("/tmp/nonexistent.sock", &stdout, &stderr)

	code := c.Run([]string{})
	if code != 2 {
		t.Errorf("Run([]) = %d, want 2", code)
	}
	if stderr.Len() == 0 {
		t.Error("expected usage message on stderr, got nothing")
	}
}

func TestUnknownSubcommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	c := NewCLI("/tmp/nonexistent.sock", &stdout, &stderr)

	code := c.Run([]string{"frobnicate"})
	if code != 2 {
		t.Errorf("Run([frobnicate]) = %d, want 2", code)
	}
	if stderr.Len() == 0 {
		t.Error("expected usage message on stderr, got nothing")
	}
}

func TestSubmitMissingCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	c := NewCLI("/tmp/nonexistent.sock", &stdout, &stderr)

	code := c.Run([]string{"submit"})
	if code != 2 {
		t.Errorf("Run([submit]) = %d, want 2", code)
	}
	if stderr.Len() == 0 {
		t.Error("expected usage message on stderr for missing command arg")
	}
}

func TestStatusMissingTaskID(t *testing.T) {
	var stdout, stderr bytes.Buffer
	c := NewCLI("/tmp/nonexistent.sock", &stdout, &stderr)

	code := c.Run([]string{"status"})
	if code != 2 {
		t.Errorf("Run([status]) = %d, want 2", code)
	}
	if stderr.Len() == 0 {
		t.Error("expected usage message on stderr for missing task-id")
	}
}

func TestCancelMissingTaskID(t *testing.T) {
	var stdout, stderr bytes.Buffer
	c := NewCLI("/tmp/nonexistent.sock", &stdout, &stderr)

	code := c.Run([]string{"cancel"})
	if code != 2 {
		t.Errorf("Run([cancel]) = %d, want 2", code)
	}
	if stderr.Len() == 0 {
		t.Error("expected usage message on stderr for missing task-id")
	}
}

// ---------------------------------------------------------------------------
// Connection failure → exit code 1
// ---------------------------------------------------------------------------

func TestSubmitConnectionFailure(t *testing.T) {
	var stdout, stderr bytes.Buffer
	badSocket := filepath.Join(t.TempDir(), "nope.sock")
	c := NewCLI(badSocket, &stdout, &stderr)

	code := c.Run([]string{"submit", "echo", "hello"})
	if code != 1 {
		t.Errorf("Run with bad socket = %d, want 1", code)
	}
	if stderr.Len() == 0 {
		t.Error("expected error on stderr for connection failure")
	}
}

func TestStatusConnectionFailure(t *testing.T) {
	var stdout, stderr bytes.Buffer
	badSocket := filepath.Join(t.TempDir(), "nope.sock")
	c := NewCLI(badSocket, &stdout, &stderr)

	code := c.Run([]string{"status", "fake-id"})
	if code != 1 {
		t.Errorf("Run with bad socket = %d, want 1", code)
	}
	if stderr.Len() == 0 {
		t.Error("expected error on stderr for connection failure")
	}
}

func TestListConnectionFailure(t *testing.T) {
	var stdout, stderr bytes.Buffer
	badSocket := filepath.Join(t.TempDir(), "nope.sock")
	c := NewCLI(badSocket, &stdout, &stderr)

	code := c.Run([]string{"list"})
	if code != 1 {
		t.Errorf("Run with bad socket = %d, want 1", code)
	}
	if stderr.Len() == 0 {
		t.Error("expected error on stderr for connection failure")
	}
}

func TestCancelConnectionFailure(t *testing.T) {
	var stdout, stderr bytes.Buffer
	badSocket := filepath.Join(t.TempDir(), "nope.sock")
	c := NewCLI(badSocket, &stdout, &stderr)

	code := c.Run([]string{"cancel", "fake-id"})
	if code != 1 {
		t.Errorf("Run with bad socket = %d, want 1", code)
	}
	if stderr.Len() == 0 {
		t.Error("expected error on stderr for connection failure")
	}
}

// ---------------------------------------------------------------------------
// Happy path: submit
// ---------------------------------------------------------------------------

func TestSubmit(t *testing.T) {
	socketPath := startTestServer(t)

	var stdout, stderr bytes.Buffer
	c := NewCLI(socketPath, &stdout, &stderr)

	code := c.Run([]string{"submit", "echo", "hello", "world"})
	if code != 0 {
		t.Fatalf("submit returned %d, want 0; stderr: %s", code, stderr.String())
	}

	output := strings.TrimSpace(stdout.String())
	if !uuidRe.MatchString(output) {
		t.Errorf("submit output %q does not contain a UUID", output)
	}
}

func TestSubmitNoExtraArgs(t *testing.T) {
	socketPath := startTestServer(t)

	var stdout, stderr bytes.Buffer
	c := NewCLI(socketPath, &stdout, &stderr)

	code := c.Run([]string{"submit", "ls"})
	if code != 0 {
		t.Fatalf("submit returned %d, want 0; stderr: %s", code, stderr.String())
	}

	output := strings.TrimSpace(stdout.String())
	if !uuidRe.MatchString(output) {
		t.Errorf("submit output %q does not contain a UUID", output)
	}
}

// ---------------------------------------------------------------------------
// Happy path: status
// ---------------------------------------------------------------------------

func TestStatus(t *testing.T) {
	socketPath := startTestServer(t)

	// First, submit a task to get an ID.
	var submitOut, submitErr bytes.Buffer
	c := NewCLI(socketPath, &submitOut, &submitErr)
	code := c.Run([]string{"submit", "echo", "hello"})
	if code != 0 {
		t.Fatalf("submit returned %d; stderr: %s", code, submitErr.String())
	}
	taskID := strings.TrimSpace(submitOut.String())

	// Give the noop executor a moment to finish.
	time.Sleep(200 * time.Millisecond)

	// Now query status.
	var statusOut, statusErr bytes.Buffer
	c2 := NewCLI(socketPath, &statusOut, &statusErr)
	code = c2.Run([]string{"status", taskID})
	if code != 0 {
		t.Fatalf("status returned %d; stderr: %s", code, statusErr.String())
	}

	output := statusOut.String()
	if !strings.Contains(output, taskID) {
		t.Errorf("status output should contain task ID %q, got:\n%s", taskID, output)
	}
	if !strings.Contains(strings.ToLower(output), "echo") {
		t.Errorf("status output should contain command name, got:\n%s", output)
	}
}

func TestStatusNotFound(t *testing.T) {
	socketPath := startTestServer(t)

	var stdout, stderr bytes.Buffer
	c := NewCLI(socketPath, &stdout, &stderr)
	code := c.Run([]string{"status", "nonexistent-id-12345"})
	if code != 1 {
		t.Errorf("status for non-existent ID returned %d, want 1", code)
	}
}

// ---------------------------------------------------------------------------
// Happy path: list
// ---------------------------------------------------------------------------

func TestListEmpty(t *testing.T) {
	socketPath := startTestServer(t)

	var stdout, stderr bytes.Buffer
	c := NewCLI(socketPath, &stdout, &stderr)

	code := c.Run([]string{"list"})
	if code != 0 {
		t.Fatalf("list returned %d; stderr: %s", code, stderr.String())
	}

	output := strings.ToUpper(stdout.String())
	// Header must contain these column names.
	for _, col := range []string{"ID", "STATUS", "COMMAND", "DURATION"} {
		if !strings.Contains(output, col) {
			t.Errorf("list header missing column %q, got:\n%s", col, stdout.String())
		}
	}
}

func TestListWithTasks(t *testing.T) {
	socketPath := startTestServer(t)

	// Submit several tasks.
	ids := make([]string, 3)
	for i := 0; i < 3; i++ {
		var out, errBuf bytes.Buffer
		c := NewCLI(socketPath, &out, &errBuf)
		code := c.Run([]string{"submit", "echo", fmt.Sprintf("task-%d", i)})
		if code != 0 {
			t.Fatalf("submit %d returned %d; stderr: %s", i, code, errBuf.String())
		}
		ids[i] = strings.TrimSpace(out.String())
	}

	// Give the executor a moment.
	time.Sleep(200 * time.Millisecond)

	var stdout, stderr bytes.Buffer
	c := NewCLI(socketPath, &stdout, &stderr)
	code := c.Run([]string{"list"})
	if code != 0 {
		t.Fatalf("list returned %d; stderr: %s", code, stderr.String())
	}

	output := stdout.String()
	lines := strings.Split(strings.TrimSpace(output), "\n")

	// At least header + 3 task lines.
	if len(lines) < 4 {
		t.Errorf("expected at least 4 lines (header + 3 tasks), got %d:\n%s", len(lines), output)
	}

	// Each submitted ID should appear somewhere in the output.
	for _, id := range ids {
		if !strings.Contains(output, id) {
			t.Errorf("list output missing task ID %q", id)
		}
	}
}

// ---------------------------------------------------------------------------
// Happy path: cancel
// ---------------------------------------------------------------------------

func TestCancel(t *testing.T) {
	socketPath := startTestServer(t)

	// Submit a task.
	var submitOut, submitErr bytes.Buffer
	c := NewCLI(socketPath, &submitOut, &submitErr)
	code := c.Run([]string{"submit", "sleep", "300"})
	if code != 0 {
		t.Fatalf("submit returned %d; stderr: %s", code, submitErr.String())
	}
	taskID := strings.TrimSpace(submitOut.String())

	// Cancel it.
	var cancelOut, cancelErr bytes.Buffer
	c2 := NewCLI(socketPath, &cancelOut, &cancelErr)
	code = c2.Run([]string{"cancel", taskID})
	if code != 0 {
		t.Fatalf("cancel returned %d; stderr: %s", code, cancelErr.String())
	}

	output := cancelOut.String()
	if !strings.Contains(output, taskID) {
		t.Errorf("cancel output should contain task ID %q, got:\n%s", taskID, output)
	}
}

// ---------------------------------------------------------------------------
// Multiple subcommands in sequence (sanity check)
// ---------------------------------------------------------------------------

func TestFullWorkflow(t *testing.T) {
	socketPath := startTestServer(t)

	// 1. Submit
	var out, errBuf bytes.Buffer
	c := NewCLI(socketPath, &out, &errBuf)
	if code := c.Run([]string{"submit", "echo", "integration"}); code != 0 {
		t.Fatalf("submit failed: code=%d stderr=%s", code, errBuf.String())
	}
	taskID := strings.TrimSpace(out.String())

	// 2. Wait for completion
	time.Sleep(300 * time.Millisecond)

	// 3. Status
	out.Reset()
	errBuf.Reset()
	c = NewCLI(socketPath, &out, &errBuf)
	if code := c.Run([]string{"status", taskID}); code != 0 {
		t.Fatalf("status failed: code=%d stderr=%s", code, errBuf.String())
	}
	statusOutput := strings.ToLower(out.String())
	if !strings.Contains(statusOutput, "done") {
		t.Errorf("expected status to show 'done' after noop execution, got:\n%s", out.String())
	}

	// 4. List
	out.Reset()
	errBuf.Reset()
	c = NewCLI(socketPath, &out, &errBuf)
	if code := c.Run([]string{"list"}); code != 0 {
		t.Fatalf("list failed: code=%d stderr=%s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), taskID) {
		t.Errorf("list should include task %q", taskID)
	}
}
