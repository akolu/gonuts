# gonuts

Test-driven Go training for experienced programmers. Build a task queue CLI from scratch.

## How It Works

Each chapter has:
1. **Reading** -- specific sections from Go docs (not "read the whole thing")
2. **Tests** -- pre-written `_test.go` files that define the contract
3. **Your job** -- write the implementation to make tests pass

```bash
cd ch01_types_and_structs
go test -v          # see what's failing
# write task.go
go test -v          # see it pass
```

Every chapter builds on prior chapters. By Chapter 11, you have a working `tq` binary.

## Chapters

| Ch | Title | Core Concept | Time |
|----|-------|-------------|------|
| 0 | [Tour of Go](#chapter-0-tour-of-go) | Language fundamentals | 3-4h |
| 1 | [Types, Structs, Task Model](#chapter-1-types-structs-and-the-task-model) | Structs, iota, zero values, Stringer | 45m |
| 2 | [Slices, Maps, In-Memory Store](#chapter-2-slices-maps-and-the-in-memory-store) | Collections, pointer receivers, mutex | 1h |
| 3 | [Interfaces, Errors, Executor Contract](#chapter-3-interfaces-errors-and-the-executor-contract) | Interfaces, error wrapping, type assertions | 1h |
| 4 | [Functions, Closures, Middleware](#chapter-4-functions-closures-and-middleware) | First-class functions, decorator pattern | 1.5h |
| 5 | [Process Execution](#chapter-5-process-execution-and-osexec) | os/exec, context cancellation/timeout | 1.5h |
| 6 | [Goroutines, Channels, Worker Pool](#chapter-6-goroutines-channels-and-the-worker-pool) | Concurrency primitives, worker pool | 2-3h |
| 7 | [JSON and Wire Protocol](#chapter-7-json-serialization-and-the-wire-protocol) | Struct tags, streaming JSON, custom marshal | 1h |
| 8 | [Unix Sockets and Server](#chapter-8-unix-sockets-and-the-server) | net.Listen, goroutine-per-connection | 2h |
| 9 | [CLI with flag](#chapter-9-cli-with-flag-and-the-client) | flag.FlagSet, subcommands, testable CLI | 1.5h |
| 10 | [Cancellation and Signals](#chapter-10-cancellation-signals-and-graceful-shutdown) | Context propagation, signal handling | 2h |
| 11 | [Testing Patterns and main](#chapter-11-testing-patterns-and-main) | Table tests, integration tests, wiring | 2h |

Total: ~18-22 hours

---

## Chapter 0: Tour of Go

Complete [A Tour of Go](https://go.dev/tour/) in its entirety. This is not optional -- the remaining chapters assume you've done this.

**Pay special attention to:**
- [Pointers](https://go.dev/tour/moretypes/1) -- you'll use these constantly
- [Interfaces](https://go.dev/tour/methods/9) through [Type assertions](https://go.dev/tour/methods/15)
- [Goroutines](https://go.dev/tour/concurrency/1) through [Exercise: Web Crawler](https://go.dev/tour/concurrency/10)

No tests for this chapter. Move on when you've finished the tour.

---

## Chapter 1: Types, Structs, and the Task Model

**Key concepts**: Struct definition, custom types, iota enums, value semantics, zero values, constructor functions, `fmt.Stringer`

What will feel weird: No real enums -- `iota` is a code generator, not a discriminated union. Zero values are meaningful. No constructor enforcement.

### Reading

1. [Effective Go -- Names](https://go.dev/doc/effective_go#names) -- exported vs unexported, MixedCaps
2. [Go Spec -- Iota](https://go.dev/ref/spec#Iota) -- how iota works in constant blocks
3. [Go Spec -- The zero value](https://go.dev/ref/spec#The_zero_value) -- every type has a useful zero
4. [Effective Go -- Commentary](https://go.dev/doc/effective_go#commentary) -- doc comments
5. [`fmt.Stringer`](https://pkg.go.dev/fmt#Stringer) -- the `String()` method convention

### Exercise

Create `ch01_types_and_structs/task.go`. Run `go test -v` to see what you need to implement.

---

## Chapter 2: Slices, Maps, and the In-Memory Store

**Key concepts**: Slices, maps, range loops, pointer receivers vs value receivers, `sync.Mutex`

What will feel weird: No map/filter/reduce -- you write `for` loops. Pointer receivers mutate, value receivers don't.

### Reading

1. [Go Blog -- Go Slices: usage and internals](https://go.dev/blog/slices-intro)
2. [Effective Go -- Maps](https://go.dev/doc/effective_go#maps) -- comma-ok idiom, nil map behavior
3. [Effective Go -- Pointers vs. Values](https://go.dev/doc/effective_go#pointers_vs_values)
4. [Go Blog -- Share Memory By Communicating](https://go.dev/blog/share-memory-by-communicating)
5. [`sync.Mutex`](https://pkg.go.dev/sync#Mutex)

### Exercise

Create `ch02_store/store.go`. Tests will run with `-race`.

Note: the store isn't used again until ch08 (server). Chapters 3-7 build other components. It comes back.

---

## Chapter 3: Interfaces, Errors, and the Executor Contract

**Key concepts**: Interface definition, implicit satisfaction, custom error types, `errors.Is`/`errors.As`, `%w` wrapping

What will feel different: No `implements` keyword. Interfaces are small (1-2 methods). Consumers define interfaces, not providers.

### Reading

1. [Effective Go -- Interfaces](https://go.dev/doc/effective_go#interfaces)
2. [Go Blog -- Error handling and Go](https://go.dev/blog/error-handling-and-go)
3. [Go Blog -- Working with Errors in Go 1.13](https://go.dev/blog/go1.13-errors) -- wrapping, Is, As
4. [Effective Go -- Errors](https://go.dev/doc/effective_go#errors) -- custom error types
5. [Go Wiki -- Accept interfaces, return structs](https://go.dev/wiki/CodeReviewComments#interfaces)

### Exercise

Create `ch03_interfaces/executor.go`.

---

## Chapter 4: Functions, Closures, and Middleware

**Key concepts**: First-class functions, function types, closures, the middleware/decorator pattern

What will feel natural: All of this from F#/TS. What's different: function types are explicit, and the adapter pattern (`ExecutorFunc`) is idiomatic Go.

### Reading

1. [Effective Go -- Functions](https://go.dev/doc/effective_go#functions) -- multiple returns, named results, defer
2. [Tour of Go -- Function closures](https://go.dev/tour/moretypes/25)
3. [`time` package overview](https://pkg.go.dev/time) -- Duration, Now, Since
4. [Effective Go -- Defer](https://go.dev/doc/effective_go#defer)

### Exercise

Create `ch04_middleware/middleware.go`.

---

## Chapter 5: Process Execution and `os/exec`

**Key concepts**: `os/exec.Cmd`, `context.Context` for cancellation, `exec.CommandContext`, exit codes

What will be new: Go's context system. Contexts thread cancellation/timeout through call chains.

### Reading

1. [`os/exec`](https://pkg.go.dev/os/exec) -- Cmd, CommandContext, CombinedOutput
2. [Go Blog -- Contexts and structs](https://go.dev/blog/context-and-structs)
3. [`context`](https://pkg.go.dev/context) -- WithTimeout, WithCancel
4. [Go Blog -- Go Concurrency Patterns: Context](https://go.dev/blog/context)
5. [`exec.ExitError`](https://pkg.go.dev/os/exec#ExitError)

### Exercise

Create `ch05_process/process.go`. Tests use real commands (`echo`, `false`, `sleep`).

---

## Chapter 6: Goroutines, Channels, and the Worker Pool

**Key concepts**: Goroutines, buffered/unbuffered channels, `select`, `sync.WaitGroup`, worker pool pattern

This is the big one. Goroutines are lightweight threads. Channels are typed pipes. `select` is a multiplexer. Take your time.

### Reading

1. [Effective Go -- Goroutines](https://go.dev/doc/effective_go#goroutines) and [Channels](https://go.dev/doc/effective_go#channels)
2. [Go Blog -- Go Concurrency Patterns](https://go.dev/blog/pipelines) -- through "Fan-out, fan-in"
3. [Effective Go -- Channels of channels](https://go.dev/doc/effective_go#chan_of_chan)
4. [Go Blog -- Advanced Go Concurrency Patterns](https://go.dev/blog/advanced-concurrency) -- skim for select loop and done channel
5. [`sync.WaitGroup`](https://pkg.go.dev/sync#WaitGroup)

### Exercise

Create `ch06_workers/pool.go`. Tests verify concurrency bounds via timing and check for goroutine leaks.

---

## Chapter 7: JSON, Serialization, and the Wire Protocol

**Key concepts**: Struct tags, `encoding/json`, streaming encode/decode, custom MarshalJSON/UnmarshalJSON

What will feel natural: JSON from TypeScript. What's different: struct tags, `omitempty`, built-in streaming.

### Reading

1. [Go Blog -- JSON and Go](https://go.dev/blog/json)
2. [`encoding/json`](https://pkg.go.dev/encoding/json) -- Encoder, Decoder, struct tags
3. [`json.RawMessage`](https://pkg.go.dev/encoding/json#RawMessage)

### Exercise

Create `ch07_protocol/protocol.go`. You'll also need to add JSON support to the task package (ch01): custom marshal/unmarshal for `Status` (as strings), and struct tags for `Task` fields (see exact tag names in the test file header). This is the first time you go back and modify an earlier chapter.

---

## Chapter 8: Unix Sockets and the Server

**Key concepts**: `net.Listen`, `net.Dial`, Unix domain sockets, goroutine-per-connection, graceful shutdown

What's different: Go's `net` package is goroutine-friendly -- one goroutine per connection is standard (no async/await).

### Reading

1. [`net`](https://pkg.go.dev/net) -- Listen, Dial, Conn, Unix socket type
2. [Effective Go -- A web server](https://go.dev/doc/effective_go#web_server)
3. [`net.Listener`](https://pkg.go.dev/net#Listener)
4. [`os/signal.NotifyContext`](https://pkg.go.dev/os/signal#NotifyContext)

### Exercise

Create `ch08_server/server.go`. Tests use real Unix sockets in temp directories.

---

## Chapter 9: CLI with `flag` and the Client

**Key concepts**: `flag` package, `FlagSet` for subcommands, `os.Args`, testable CLI via `io.Writer`

### Reading

1. [`flag`](https://pkg.go.dev/flag) -- FlagSet for subcommands
2. [`text/tabwriter`](https://pkg.go.dev/text/tabwriter)
3. [`fmt.Fprintf`](https://pkg.go.dev/fmt#Fprintf)

### Exercise

Create `ch09_cli/cli.go`. Tests start a real server and run CLI commands against it.

---

## Chapter 10: Cancellation, Signals, and Graceful Shutdown

**Key concepts**: `context.WithCancel` propagation, `os/signal.NotifyContext`, cascading cancellation

This wires cancellation through the entire system -- from OS signal to context to goroutine to child process.

### Reading

1. [`os/signal`](https://pkg.go.dev/os/signal) -- NotifyContext
2. [Go Blog -- Contexts and structs](https://go.dev/blog/context-and-structs) (re-read)
3. [`sync.Map`](https://pkg.go.dev/sync#Map)
4. [`syscall` signals](https://pkg.go.dev/syscall) -- SIGINT, SIGTERM

### Exercise

Create `ch10_cancel/cancel.go`. Integration tests verify real task cancellation.

---

## Chapter 11: Testing Patterns and `main`

**Key concepts**: Integration testing, `t.Helper()`, `t.Cleanup()`, `t.TempDir()`, building the binary

### Reading

1. [Go Blog -- Using Subtests and Sub-benchmarks](https://go.dev/blog/subtests)
2. [`testing`](https://pkg.go.dev/testing) -- T.Run, T.Helper, T.Cleanup, T.TempDir
3. [Go Wiki -- TableDrivenTests](https://go.dev/wiki/TableDrivenTests)
4. [How to Write Go Code -- Testing](https://go.dev/doc/code#Testing)

### Exercise

Create `ch11_main/main.go` that wires everything together. Integration tests prove the system works end-to-end.

---

## Design Principles

1. **No chapter is throwaway.** Every exercise produces code used by later chapters.
2. **The order follows dependency, not difficulty.** You need the worker pool before the server.
3. **Reading lists are specific.** "Read the Pointers vs. Values section" not "read Effective Go."
4. **Tests enforce Go idioms.** `-race` in ch02 forces proper sync. `io.Writer` in ch09 forces testable design. Goroutine leak checks in ch06 force proper cleanup.
5. **The project is realistic.** You're building something close to pepper -- process management, Unix sockets, goroutine pools, CLI. The patterns transfer directly.
