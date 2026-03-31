// Package server - Test file for Chapter 8: Unix Socket Server
//
// Student: create server.go in this package with the following:
//
//   type Server struct{ ... }
//
//   func NewServer(socketPath string, store *store.Store, pool *workers.Pool) *Server
//     - Creates a server that will listen on the given Unix domain socket path.
//     - Uses the store for task persistence and the pool for task execution.
//
//   func (s *Server) Start(ctx context.Context) error
//     - Removes any stale socket file at socketPath before listening.
//     - Listens on the Unix domain socket.
//     - Accepts connections in a loop; each connection is handled in its own
//       goroutine.
//     - When ctx is cancelled, the listener closes and Start returns.
//
//   Connection protocol (per connection):
//     - Read newline-delimited JSON requests (one protocol.Request per line)
//       using json.Decoder.
//     - For each request, produce a protocol.Response and write it back using
//       json.Encoder.
//     - Request types:
//       "submit"  — Create a new task from Request.Command + Request.Args,
//                   add it to the store, submit it to the pool.
//                   Response: OK=true, Task=the new task.
//       "status"  — Look up Request.TaskID in the store.
//                   Response: OK=true, Task=the found task.
//                   If not found: OK=false, Error="task not found".
//       "list"    — Return all tasks from the store.
//                   Response: OK=true, Tasks=all tasks.
//       "cancel"  — Stub: return OK=true (does not actually cancel yet).
//       unknown   — Response: OK=false, Error="unknown request type".
//
// Dependencies (student must have completed):
//   - ch01_types_and_structs (task package)
//   - ch02_store (store package)
//   - ch03_interfaces (executor package)
//   - ch06_workers (workers package)
//   - ch07_protocol (protocol package)
package server

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/akolu/gonuts/ch01_types_and_structs"
	"github.com/akolu/gonuts/ch02_store"
	"github.com/akolu/gonuts/ch06_workers"
	"github.com/akolu/gonuts/ch07_protocol"
)

// ---------------------------------------------------------------------------
// Noop executor — tasks succeed immediately without running a real process.
// ---------------------------------------------------------------------------

type noopExecutor struct{}

func (e *noopExecutor) Execute(_ context.Context, t *task.Task) error {
	t.StartedAt = time.Now()
	t.FinishedAt = time.Now()
	t.Status = task.StatusDone
	t.ExitCode = 0
	return nil
}

// ---------------------------------------------------------------------------
// Test helper: connect to socket, send request, read response
// ---------------------------------------------------------------------------

func sendRequest(t *testing.T, socketPath string, req protocol.Request) protocol.Response {
	t.Helper()

	conn, err := net.Dial("unix", socketPath)
	if err != nil {
		t.Fatalf("failed to connect to socket: %v", err)
	}
	defer conn.Close()

	// Set a deadline so tests don't hang forever.
	conn.SetDeadline(time.Now().Add(5 * time.Second))

	enc := json.NewEncoder(conn)
	dec := json.NewDecoder(conn)

	if err := enc.Encode(req); err != nil {
		t.Fatalf("failed to encode request: %v", err)
	}

	var resp protocol.Response
	if err := dec.Decode(&resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	return resp
}

// sendRequests sends multiple requests on a single connection and reads
// one response per request.
func sendRequests(t *testing.T, socketPath string, reqs []protocol.Request) []protocol.Response {
	t.Helper()

	conn, err := net.Dial("unix", socketPath)
	if err != nil {
		t.Fatalf("failed to connect to socket: %v", err)
	}
	defer conn.Close()

	conn.SetDeadline(time.Now().Add(5 * time.Second))

	enc := json.NewEncoder(conn)
	dec := json.NewDecoder(conn)

	var responses []protocol.Response
	for _, req := range reqs {
		if err := enc.Encode(req); err != nil {
			t.Fatalf("failed to encode request: %v", err)
		}
		var resp protocol.Response
		if err := dec.Decode(&resp); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}
		responses = append(responses, resp)
	}

	return responses
}

// startTestServer creates a store, pool, and server, starts them, and returns
// a cleanup function. The server is ready to accept connections when this returns.
func startTestServer(t *testing.T) (string, context.CancelFunc) {
	t.Helper()

	socketPath := filepath.Join(t.TempDir(), "test.sock")

	st := store.NewStore()
	pool := workers.NewPool(2, &noopExecutor{})
	srv := NewServer(socketPath, st, pool)

	ctx, cancel := context.WithCancel(context.Background())

	pool.Start(ctx)

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Start(ctx)
	}()

	// Wait for the socket to become available.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(socketPath); err == nil {
			// Also try to connect to verify the listener is actually accepting.
			conn, err := net.Dial("unix", socketPath)
			if err == nil {
				conn.Close()
				return socketPath, cancel
			}
		}
		time.Sleep(10 * time.Millisecond)
	}

	cancel()
	t.Fatalf("server did not start within 2 seconds")
	return "", nil // unreachable
}

// ---------------------------------------------------------------------------
// NewServer
// ---------------------------------------------------------------------------

func TestNewServer(t *testing.T) {
	socketPath := filepath.Join(t.TempDir(), "test.sock")
	st := store.NewStore()
	pool := workers.NewPool(1, &noopExecutor{})

	srv := NewServer(socketPath, st, pool)
	if srv == nil {
		t.Fatal("NewServer returned nil")
	}
}

// ---------------------------------------------------------------------------
// Submit request
// ---------------------------------------------------------------------------

func TestSubmit(t *testing.T) {
	socketPath, cancel := startTestServer(t)
	defer cancel()

	resp := sendRequest(t, socketPath, protocol.Request{
		Type:    "submit",
		Command: "echo",
		Args:    []string{"hello"},
	})

	if !resp.OK {
		t.Fatalf("expected OK=true, got OK=false, error=%q", resp.Error)
	}
	if resp.Task == nil {
		t.Fatal("expected Task in response, got nil")
	}
	if resp.Task.Command != "echo" {
		t.Errorf("Task.Command = %q, want %q", resp.Task.Command, "echo")
	}
	if len(resp.Task.Args) != 1 || resp.Task.Args[0] != "hello" {
		t.Errorf("Task.Args = %v, want [hello]", resp.Task.Args)
	}
	if resp.Task.ID == "" {
		t.Error("Task.ID should not be empty")
	}
}

// ---------------------------------------------------------------------------
// Status request
// ---------------------------------------------------------------------------

func TestStatus(t *testing.T) {
	socketPath, cancel := startTestServer(t)
	defer cancel()

	// First submit a task.
	submitResp := sendRequest(t, socketPath, protocol.Request{
		Type:    "submit",
		Command: "echo",
		Args:    []string{"hello"},
	})
	if !submitResp.OK || submitResp.Task == nil {
		t.Fatalf("submit failed: %+v", submitResp)
	}
	taskID := submitResp.Task.ID

	// Give the pool a moment to execute the task.
	time.Sleep(100 * time.Millisecond)

	// Now query status.
	statusResp := sendRequest(t, socketPath, protocol.Request{
		Type:   "status",
		TaskID: taskID,
	})

	if !statusResp.OK {
		t.Fatalf("status request failed: error=%q", statusResp.Error)
	}
	if statusResp.Task == nil {
		t.Fatal("expected Task in status response, got nil")
	}
	if statusResp.Task.ID != taskID {
		t.Errorf("Task.ID = %q, want %q", statusResp.Task.ID, taskID)
	}
}

func TestStatusNotFound(t *testing.T) {
	socketPath, cancel := startTestServer(t)
	defer cancel()

	resp := sendRequest(t, socketPath, protocol.Request{
		Type:   "status",
		TaskID: "nonexistent-task-id",
	})

	if resp.OK {
		t.Error("expected OK=false for nonexistent task")
	}
	if resp.Error == "" {
		t.Error("expected error message for nonexistent task")
	}
}

// ---------------------------------------------------------------------------
// List request
// ---------------------------------------------------------------------------

func TestListEmpty(t *testing.T) {
	socketPath, cancel := startTestServer(t)
	defer cancel()

	resp := sendRequest(t, socketPath, protocol.Request{Type: "list"})

	if !resp.OK {
		t.Fatalf("list failed: error=%q", resp.Error)
	}
	// Tasks may be nil or empty slice — both are acceptable for no tasks.
	if resp.Tasks != nil && len(resp.Tasks) != 0 {
		t.Errorf("expected empty tasks list, got %d tasks", len(resp.Tasks))
	}
}

func TestListAfterSubmit(t *testing.T) {
	socketPath, cancel := startTestServer(t)
	defer cancel()

	// Submit two tasks.
	sendRequest(t, socketPath, protocol.Request{
		Type: "submit", Command: "echo", Args: []string{"one"},
	})
	sendRequest(t, socketPath, protocol.Request{
		Type: "submit", Command: "echo", Args: []string{"two"},
	})

	resp := sendRequest(t, socketPath, protocol.Request{Type: "list"})

	if !resp.OK {
		t.Fatalf("list failed: error=%q", resp.Error)
	}
	if len(resp.Tasks) != 2 {
		t.Errorf("expected 2 tasks, got %d", len(resp.Tasks))
	}
}

// ---------------------------------------------------------------------------
// Cancel request (stub)
// ---------------------------------------------------------------------------

func TestCancel(t *testing.T) {
	socketPath, cancel := startTestServer(t)
	defer cancel()

	resp := sendRequest(t, socketPath, protocol.Request{
		Type:   "cancel",
		TaskID: "some-task-id",
	})

	if !resp.OK {
		t.Errorf("cancel stub should return OK=true, got error=%q", resp.Error)
	}
}

// ---------------------------------------------------------------------------
// Unknown request type
// ---------------------------------------------------------------------------

func TestUnknownRequestType(t *testing.T) {
	socketPath, cancel := startTestServer(t)
	defer cancel()

	resp := sendRequest(t, socketPath, protocol.Request{Type: "bogus"})

	if resp.OK {
		t.Error("expected OK=false for unknown request type")
	}
	if resp.Error == "" {
		t.Error("expected error message for unknown request type")
	}
}

// ---------------------------------------------------------------------------
// Multiple requests on one connection
// ---------------------------------------------------------------------------

func TestMultipleRequestsOnOneConnection(t *testing.T) {
	socketPath, cancel := startTestServer(t)
	defer cancel()

	reqs := []protocol.Request{
		{Type: "submit", Command: "echo", Args: []string{"a"}},
		{Type: "submit", Command: "echo", Args: []string{"b"}},
		{Type: "list"},
	}

	responses := sendRequests(t, socketPath, reqs)

	if len(responses) != 3 {
		t.Fatalf("expected 3 responses, got %d", len(responses))
	}

	// First two should be submit responses.
	for i := 0; i < 2; i++ {
		if !responses[i].OK {
			t.Errorf("response[%d] OK=false, error=%q", i, responses[i].Error)
		}
		if responses[i].Task == nil {
			t.Errorf("response[%d] Task is nil", i)
		}
	}

	// Third is list — should have at least 2 tasks.
	if !responses[2].OK {
		t.Errorf("list response OK=false, error=%q", responses[2].Error)
	}
	if len(responses[2].Tasks) < 2 {
		t.Errorf("list returned %d tasks, want >= 2", len(responses[2].Tasks))
	}
}

// ---------------------------------------------------------------------------
// Stale socket cleanup
// ---------------------------------------------------------------------------

func TestStaleSocketCleanup(t *testing.T) {
	socketPath := filepath.Join(t.TempDir(), "stale.sock")

	// Create a stale socket file.
	if err := os.WriteFile(socketPath, []byte("stale"), 0600); err != nil {
		t.Fatalf("failed to create stale file: %v", err)
	}

	st := store.NewStore()
	pool := workers.NewPool(1, &noopExecutor{})
	srv := NewServer(socketPath, st, pool)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	pool.Start(ctx)

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Start(ctx)
	}()

	// Wait for the socket to become available.
	deadline := time.Now().Add(2 * time.Second)
	started := false
	for time.Now().Before(deadline) {
		conn, err := net.Dial("unix", socketPath)
		if err == nil {
			conn.Close()
			started = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	if !started {
		t.Fatal("server did not start — stale socket may not have been cleaned up")
	}

	// Verify the server works.
	resp := sendRequest(t, socketPath, protocol.Request{Type: "list"})
	if !resp.OK {
		t.Errorf("list failed after stale socket cleanup: error=%q", resp.Error)
	}
}

// ---------------------------------------------------------------------------
// Graceful shutdown
// ---------------------------------------------------------------------------

func TestGracefulShutdown(t *testing.T) {
	socketPath, cancel := startTestServer(t)

	// Cancel the context to trigger shutdown.
	cancel()

	// The server should stop accepting connections shortly after.
	deadline := time.Now().Add(2 * time.Second)
	stopped := false
	for time.Now().Before(deadline) {
		conn, err := net.Dial("unix", socketPath)
		if err != nil {
			stopped = true
			break
		}
		conn.Close()
		time.Sleep(10 * time.Millisecond)
	}

	if !stopped {
		t.Error("server still accepting connections after context cancellation")
	}
}

// ---------------------------------------------------------------------------
// Concurrent connections
// ---------------------------------------------------------------------------

func TestConcurrentConnections(t *testing.T) {
	socketPath, cancel := startTestServer(t)
	defer cancel()

	const numClients = 10
	errs := make(chan error, numClients)
	taskIDs := make(chan string, numClients)

	for i := 0; i < numClients; i++ {
		go func() {
			resp := sendRequest(t, socketPath, protocol.Request{
				Type:    "submit",
				Command: "echo",
				Args:    []string{"concurrent"},
			})
			if !resp.OK {
				errs <- &net.OpError{Op: "submit", Err: &net.AddrError{Err: resp.Error}}
				return
			}
			if resp.Task == nil {
				errs <- &net.OpError{Op: "submit", Err: &net.AddrError{Err: "nil task"}}
				return
			}
			taskIDs <- resp.Task.ID
			errs <- nil
		}()
	}

	var ids []string
	for i := 0; i < numClients; i++ {
		if err := <-errs; err != nil {
			t.Errorf("client error: %v", err)
		}
	}
	close(taskIDs)
	for id := range taskIDs {
		ids = append(ids, id)
	}

	// Verify all tasks were created.
	resp := sendRequest(t, socketPath, protocol.Request{Type: "list"})
	if !resp.OK {
		t.Fatalf("list failed: %q", resp.Error)
	}
	if len(resp.Tasks) < numClients {
		t.Errorf("list returned %d tasks, want >= %d", len(resp.Tasks), numClients)
	}

	// All IDs should be unique.
	seen := make(map[string]bool)
	for _, id := range ids {
		if seen[id] {
			t.Errorf("duplicate task ID: %s", id)
		}
		seen[id] = true
	}
}
