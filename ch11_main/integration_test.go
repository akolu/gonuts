// Package main - Test file for Chapter 11: Integration (Final Chapter)
//
// Student: create main.go in this directory (package main) with the following:
//
//   func run(socketPath string, workers int, stdout, stderr io.Writer) error
//     A testable entry point that wires everything together:
//       1. Creates a store.Store (ch02).
//       2. Creates a process.Executor (ch05) — executes real OS commands.
//       3. Creates a workers.Pool (ch06) with the given worker count.
//       4. Creates and starts a server.Server (ch08) listening on socketPath.
//       5. Returns nil when the server shuts down cleanly, or an error on failure.
//     The server should run until the context is cancelled or it encounters a
//     fatal error. stdout/stderr are available for any diagnostic output.
//
//   func main()
//     The real entry point. It should:
//       - Choose a socket path (e.g., /tmp/gonuts.sock or from an env var).
//       - Choose a worker count (e.g., 4 or from an env var).
//       - Call run() with os.Stdout and os.Stderr.
//       - Call os.Exit(1) if run() returns an error.
//
// This test file exercises the complete system end-to-end: server, CLI, real
// process execution, task lifecycle, and cancellation.
//
// Required imports across your implementation:
//   github.com/akolu/gonuts/ch01_types_and_structs
//   github.com/akolu/gonuts/ch02_store
//   github.com/akolu/gonuts/ch03_interfaces
//   github.com/akolu/gonuts/ch05_process
//   github.com/akolu/gonuts/ch06_workers
//   github.com/akolu/gonuts/ch07_protocol
//   github.com/akolu/gonuts/ch08_server
//   github.com/akolu/gonuts/ch09_cli
//   github.com/akolu/gonuts/ch10_cancel
package main

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/akolu/gonuts/ch09_cli"
)

var uuidRe = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)

// ---------------------------------------------------------------------------
// Helper: start the server via run() in a background goroutine.
// Returns the socket path. The server is torn down via t.Cleanup.
// ---------------------------------------------------------------------------

func startServer(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	socketPath := filepath.Join(dir, "gonuts.sock")

	ctx, cancel := context.WithCancel(context.Background())
	serverDone := make(chan error, 1)

	go func() {
		var stdout, stderr bytes.Buffer
		serverDone <- runWithContext(ctx, socketPath, 4, &stdout, &stderr)
	}()

	// Wait for the socket to become available.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if conn, err := net.Dial("unix", socketPath); err == nil {
			conn.Close()
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	// Verify the socket is actually reachable.
	conn, err := net.Dial("unix", socketPath)
	if err != nil {
		cancel()
		t.Fatalf("server did not start within 5s: %v", err)
	}
	conn.Close()

	t.Cleanup(func() {
		cancel()
		select {
		case <-serverDone:
		case <-time.After(5 * time.Second):
			t.Log("warning: server did not shut down within 5s of cancel")
		}
	})

	return socketPath
}

// runCLI is a helper that creates a CLI, runs it, and returns stdout, stderr, and exit code.
func runCLI(t *testing.T, socketPath string, args ...string) (stdout string, stderr string, code int) {
	t.Helper()
	var outBuf, errBuf bytes.Buffer
	c := cli.NewCLI(socketPath, &outBuf, &errBuf)
	code = c.Run(args)
	return outBuf.String(), errBuf.String(), code
}

// submitTask submits a task via CLI and returns the task ID. Fails the test on error.
func submitTask(t *testing.T, socketPath string, command string, args ...string) string {
	t.Helper()
	cliArgs := append([]string{"submit", command}, args...)
	stdout, stderr, code := runCLI(t, socketPath, cliArgs...)
	if code != 0 {
		t.Fatalf("submit %q failed: code=%d stderr=%s", command, code, stderr)
	}
	id := strings.TrimSpace(stdout)
	if !uuidRe.MatchString(id) {
		t.Fatalf("submit did not return a UUID, got: %q", id)
	}
	return id
}

// ---------------------------------------------------------------------------
// runWithContext: wrapper around run() that accepts a context.
//
// The student's run() signature is:
//   func run(socketPath string, workers int, stdout, stderr io.Writer) error
//
// Since the test needs to cancel the server, we provide this adapter.
// The student MUST also implement:
//   func runWithContext(ctx context.Context, socketPath string, workers int, stdout, stderr io.Writer) error
//
// This is the context-aware variant that the server uses internally.
// If the student only has run(), they should factor out runWithContext() and
// have run() call it with context.Background().
// ---------------------------------------------------------------------------
// (The test imports runWithContext directly from package main.)

// ---------------------------------------------------------------------------
// Test: the binary builds
// ---------------------------------------------------------------------------

func TestBinaryBuilds(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping build test in short mode")
	}

	dir := t.TempDir()
	binPath := filepath.Join(dir, "gonuts")

	cmd := exec.Command("go", "build", "-o", binPath, ".")
	cmd.Dir = filepath.Join(goModRoot(t), "ch11_main")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")

	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build failed:\n%s\n%v", output, err)
	}

	info, err := os.Stat(binPath)
	if err != nil {
		t.Fatalf("built binary not found: %v", err)
	}
	if info.Size() == 0 {
		t.Fatal("built binary is empty")
	}
}

// goModRoot returns the root of the Go module (directory containing go.mod).
func goModRoot(t *testing.T) string {
	t.Helper()
	cmd := exec.Command("go", "env", "GOMOD")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go env GOMOD: %v", err)
	}
	modFile := strings.TrimSpace(string(out))
	if modFile == "" || modFile == os.DevNull {
		t.Fatal("not inside a Go module")
	}
	return filepath.Dir(modFile)
}

// ---------------------------------------------------------------------------
// Test: end-to-end happy path
// ---------------------------------------------------------------------------

func TestEndToEnd(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	// Entire test must complete within 30 seconds.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	done := make(chan struct{})
	go func() {
		defer close(done)
		t.Run("integration", func(t *testing.T) {
			testEndToEnd(t)
		})
	}()

	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("test timed out after 30 seconds")
	}
}

func testEndToEnd(t *testing.T) {
	socketPath := startServer(t)

	// ---------------------------------------------------------------
	// 1. Submit 3 fast tasks: "echo a", "echo b", "echo c"
	// ---------------------------------------------------------------
	ids := make([]string, 3)
	for i, arg := range []string{"a", "b", "c"} {
		ids[i] = submitTask(t, socketPath, "echo", arg)
		t.Logf("submitted task %d: %s", i, ids[i])
	}

	// Verify all IDs are unique.
	seen := make(map[string]bool)
	for _, id := range ids {
		if seen[id] {
			t.Fatalf("duplicate task ID: %s", id)
		}
		seen[id] = true
	}

	// ---------------------------------------------------------------
	// 2. List tasks — should show all 3.
	// ---------------------------------------------------------------
	stdout, stderr, code := runCLI(t, socketPath, "list")
	if code != 0 {
		t.Fatalf("list failed: code=%d stderr=%s", code, stderr)
	}
	for _, id := range ids {
		if !strings.Contains(stdout, id) {
			t.Errorf("list output missing task %s:\n%s", id, stdout)
		}
	}

	// ---------------------------------------------------------------
	// 3. Wait for the echo tasks to complete (they are very fast).
	// ---------------------------------------------------------------
	deadline := time.Now().Add(10 * time.Second)
	for _, id := range ids {
		for {
			if time.Now().After(deadline) {
				t.Fatalf("task %s did not complete within 10s", id)
			}
			out, _, rc := runCLI(t, socketPath, "status", id)
			if rc != 0 {
				t.Fatalf("status %s failed with code %d", id, rc)
			}
			lower := strings.ToLower(out)
			if strings.Contains(lower, "done") {
				break
			}
			if strings.Contains(lower, "failed") {
				t.Fatalf("task %s failed unexpectedly:\n%s", id, out)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}

	// ---------------------------------------------------------------
	// 4. Verify each task shows StatusDone via status command.
	// ---------------------------------------------------------------
	for _, id := range ids {
		stdout, stderr, code := runCLI(t, socketPath, "status", id)
		if code != 0 {
			t.Errorf("status %s: code=%d stderr=%s", id, code, stderr)
			continue
		}
		lower := strings.ToLower(stdout)
		if !strings.Contains(lower, "done") {
			t.Errorf("task %s: expected 'done' in status output, got:\n%s", id, stdout)
		}
	}

	// ---------------------------------------------------------------
	// 5. Submit a long-running task and cancel it.
	// ---------------------------------------------------------------
	sleepID := submitTask(t, socketPath, "sleep", "30")
	t.Logf("submitted sleep task: %s", sleepID)

	// Give it a moment to start.
	time.Sleep(500 * time.Millisecond)

	// Cancel it.
	stdout, stderr, code = runCLI(t, socketPath, "cancel", sleepID)
	if code != 0 {
		t.Fatalf("cancel %s: code=%d stderr=%s", sleepID, code, stderr)
	}
	if !strings.Contains(stdout, sleepID) {
		t.Errorf("cancel output should contain task ID %s, got:\n%s", sleepID, stdout)
	}

	// ---------------------------------------------------------------
	// 6. Verify cancelled task shows failed status.
	// ---------------------------------------------------------------
	// Poll for a moment — the worker may need time to notice the cancel.
	deadline = time.Now().Add(5 * time.Second)
	var lastStatus string
	for time.Now().Before(deadline) {
		out, _, rc := runCLI(t, socketPath, "status", sleepID)
		if rc != 0 {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		lastStatus = strings.ToLower(out)
		if strings.Contains(lastStatus, "failed") || strings.Contains(lastStatus, "cancel") {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !strings.Contains(lastStatus, "failed") && !strings.Contains(lastStatus, "cancel") {
		t.Errorf("cancelled task %s should show failed/cancelled status, got:\n%s", sleepID, lastStatus)
	}

	// ---------------------------------------------------------------
	// 7. Final list should show all tasks (3 done + 1 failed/cancelled).
	// ---------------------------------------------------------------
	stdout, stderr, code = runCLI(t, socketPath, "list")
	if code != 0 {
		t.Fatalf("final list: code=%d stderr=%s", code, stderr)
	}
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	// Header + at least 4 tasks.
	if len(lines) < 5 {
		t.Errorf("expected at least 5 lines (header + 4 tasks), got %d:\n%s", len(lines), stdout)
	}
	allIDs := append(ids, sleepID)
	for _, id := range allIDs {
		if !strings.Contains(stdout, id) {
			t.Errorf("final list missing task %s", id)
		}
	}

	t.Log("end-to-end integration test passed")
}

// ---------------------------------------------------------------------------
// Test: submit and immediately check list count
// ---------------------------------------------------------------------------

func TestListCountMatchesSubmissions(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	socketPath := startServer(t)

	const taskCount = 5
	for i := 0; i < taskCount; i++ {
		submitTask(t, socketPath, "echo", fmt.Sprintf("count-%d", i))
	}

	stdout, stderr, code := runCLI(t, socketPath, "list")
	if code != 0 {
		t.Fatalf("list failed: code=%d stderr=%s", code, stderr)
	}

	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	// First line is header; remaining lines are tasks.
	taskLines := len(lines) - 1
	if taskLines < taskCount {
		t.Errorf("expected at least %d task lines, got %d:\n%s", taskCount, taskLines, stdout)
	}
}
