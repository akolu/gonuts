// Package main - Test file for Chapter 11: Integration (Final Chapter)
//
// Student: create main.go in this directory (package main) with the following:
//
//   func run(socketPath string, workers int, stdout, stderr io.Writer) error
//     A testable entry point that wires everything together:
//       1. Creates a store.NewStore() (ch02).
//       2. Creates a process.NewProcessExecutor() (ch05) — executes real OS commands.
//       3. Creates a workers.NewPool(workers, executor) (ch06).
//       4. Creates a server.NewServer(socketPath, store, pool) (ch08).
//       5. Starts the pool (pool.Start(ctx)) and the server (srv.Start(ctx)).
//       6. Returns nil when the server shuts down cleanly, or an error on failure.
//     The server should run until the context is cancelled or it encounters a
//     fatal error. stdout/stderr are available for any diagnostic output.
//
//   func runWithContext(ctx context.Context, socketPath string, workers int, stdout, stderr io.Writer) error
//     Same as run(), but accepts an external context for cancellation.
//     run() should call runWithContext(context.Background(), ...).
//     The tests use this to cleanly shut down the server.
//
//   func main()
//     The real entry point. It should:
//       - Choose a socket path (e.g., /tmp/gonuts.sock or from an env var).
//       - Choose a worker count (e.g., 4 or from an env var).
//       - Call run() with os.Stdout and os.Stderr.
//       - Call os.Exit(1) if run() returns a non-nil error.
//
// IMPORTANT: To make cancellation work end-to-end, you will need to evolve
// your ch08 server to integrate the cancel.Manager from ch10. The ch08 "cancel"
// request was a stub — here it must actually cancel a running task's context.
// Wire a cancel.Manager into your server: register each task's cancel function
// when submitting to the pool, and call Manager.Cancel() when handling cancel
// requests.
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
// Helper: start the server via runWithContext() in a background goroutine.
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

// runCLI creates a CLI, runs it, and returns stdout, stderr, and exit code.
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

// waitForStatus polls the status of a task until it matches one of the given
// statuses (case-insensitive substring match) or the timeout expires.
func waitForStatus(t *testing.T, socketPath, taskID string, timeout time.Duration, statuses ...string) string {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var lastOutput string
	for time.Now().Before(deadline) {
		out, _, rc := runCLI(t, socketPath, "status", taskID)
		if rc != 0 {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		lastOutput = out
		lower := strings.ToLower(out)
		for _, s := range statuses {
			if strings.Contains(lower, s) {
				return lastOutput
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("task %s did not reach status %v within %v; last output:\n%s",
		taskID, statuses, timeout, lastOutput)
	return "" // unreachable
}

// goModRoot returns the directory containing go.mod.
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

// ---------------------------------------------------------------------------
// Test: end-to-end happy path
// ---------------------------------------------------------------------------

func TestEndToEnd(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	// Entire test must complete within 30 seconds.
	deadline := time.NewTimer(30 * time.Second)
	defer deadline.Stop()

	done := make(chan struct{})
	go func() {
		defer close(done)
		testEndToEnd(t)
	}()

	select {
	case <-done:
	case <-deadline.C:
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
	// 3. Wait for all echo tasks to reach "done" status.
	// ---------------------------------------------------------------
	for _, id := range ids {
		waitForStatus(t, socketPath, id, 10*time.Second, "done")
	}

	// ---------------------------------------------------------------
	// 4. Verify each task shows done via the status command.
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

	// Wait for it to start running.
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
	// 6. Verify cancelled task shows failed/cancelled status.
	// ---------------------------------------------------------------
	waitForStatus(t, socketPath, sleepID, 5*time.Second, "failed", "cancel")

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

// ---------------------------------------------------------------------------
// Test: server shuts down cleanly when context is cancelled
// ---------------------------------------------------------------------------

func TestServerShutdown(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	dir := t.TempDir()
	socketPath := filepath.Join(dir, "shutdown.sock")

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() {
		var stdout, stderr bytes.Buffer
		done <- runWithContext(ctx, socketPath, 2, &stdout, &stderr)
	}()

	// Wait for the server to start.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if conn, err := net.Dial("unix", socketPath); err == nil {
			conn.Close()
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	// Cancel and verify clean shutdown.
	cancel()

	select {
	case err := <-done:
		// nil error or context.Canceled are both acceptable.
		if err != nil && !strings.Contains(err.Error(), "context canceled") {
			t.Errorf("runWithContext returned unexpected error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server did not shut down within 5s of context cancellation")
	}
}
