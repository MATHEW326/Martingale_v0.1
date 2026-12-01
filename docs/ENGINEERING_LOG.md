## [2026-12-01] Gave the core a safe baseline and a cancellable swarm

### What I Built

Milestone 1 establishes the first runnable Go slice under `core/`. The baseline runner executes a calm HTTP request and preserves the status, cloned headers, body, and elapsed time needed by a later differential analyzer. The swarm package adds a bounded goroutine pool with a reusable HTTP transport, request-level context propagation, completion-order results, and an explicit hostname allowlist.

The tests use only local `httptest.Server` instances. They cover baseline response capture, pre-cancelled requests, concurrent job execution, the concurrency ceiling, allowlist rejection, and pool shutdown after cancellation.

### Why I Built It This Way (Trade-offs & Decisions)

The baseline response is deliberately small and transport-oriented: later probes can interpret it without coupling the runner to security-specific concepts. The swarm validates each URL before dispatch, which makes the safety boundary unavoidable for every job rather than relying on callers to remember a separate check.

The pool emits results as workers finish instead of preserving input order. That keeps the worker path simple and lets a future telemetry layer consume events immediately. The concurrency limit is checked at construction time, while the default HTTP transport reuses idle connections and applies a client timeout so a stalled target cannot hold workers forever.

### Gotchas & Rough Edges

The allowlist currently matches parsed hostnames exactly and does not yet support ports, subdomains, CIDR ranges, or richer authorization policies. Response bodies are closed by the swarm but intentionally not retained; Milestone 2 will need a probe-specific response model for comparing bodies and headers. The pool returns validation errors through the result stream, while configuration errors fail fast during construction.

The regular test suite passes in this environment. The race detector could not be run because the available Go toolchain targets Windows/386 and the alternate amd64 invocation has cgo disabled; that should be rerun in a cgo-enabled amd64 environment.

## [2026-12-01] Made stress waves tell apart ordinary errors from security regressions

### What I Built

Milestone 2 adds a small probe contract, a single-use release barrier, and two local defensive checks. The idempotency probe replays one state-changing request together and flags more than one successful response. The error-leak probe compares a calm response with a synchronized stress wave and flags a configured sensitive marker that appears only during stress.

The diff package converts a broken probe invariant into a typed finding and suppresses it when the same evidence was already present in the baseline. Both probes and the diff tests use in-process `httptest.Server` targets: one simulates a double-accepting mutation and the other emits an internal path only after the first request.

### Why I Built It This Way (Trade-offs & Decisions)

The probes own their request semantics while sharing a narrow `Probe` interface, so future rate-limit checks can use the same baseline/stress lifecycle without making the orchestrator security-specific. A barrier is explicit rather than relying on worker scheduling; the test can therefore say that requests were released as one wave.

The diff layer intentionally receives probe results instead of inspecting raw HTTP traffic itself. That keeps security invariants close to their probes while giving the reporting layer one stable finding shape. The current marker-based leak check is deliberately configurable and conservative; it does not attempt to classify every possible secret or framework error.

### Gotchas & Rough Edges

The barrier is single-use and a canceled probe returns only responses that completed before cancellation. The idempotency diff currently treats a successful calm response as the expected reference state, while the error-leak diff extracts the marker from the probe evidence string; both are adequate for this milestone but should become structured fields before a public API is frozen. Probe requests currently use the standard HTTP client and do not yet reuse the swarm’s transport configuration.

### How to Verify It

From the repository root:

```powershell
Set-Location .\core
go test ./...
```

### Up Next

Add the Go-to-Python bridge with opaque handles, panic-safe exported functions, typed Python findings, and context-managed session cleanup.

## [2026-12-01] Put a narrow Python doorway in front of the Go engine

### What I Built

Milestone 3 adds a local JSON-lines bridge under `core/cmd/bridge`. The Go registry keeps engines in a mutex-protected map keyed by `uint64`; Python receives only that number. The bridge supports session creation with an explicit hostname allowlist, baseline execution, the existing error-leak scan, and handle cleanup. Each request is wrapped by a panic recovery boundary and returns structured JSON success or error data.

The Python package now has a low-level subprocess transport, a context-managed `Session`, and typed `Baseline` and `Finding` dataclasses. `Finding.to_prompt_context()` gives future agent integrations a sanitized text representation without requiring them to know anything about Go or the bridge protocol. An integration test starts a local Python HTTP server, creates a session, runs a baseline and stress scan, checks the typed finding, and exercises `__exit__` cleanup.

### Why I Built It This Way (Trade-offs & Decisions)

The architecture allows either c-shared or local RPC. JSON-lines RPC is the safer fit for this environment because it keeps the ABI surface tiny, avoids cgo and GIL interactions, and still honors the important boundary rules: opaque handles, serialized data only, no retained cross-language pointers, and no callbacks. The subprocess is also easy to replace later with a packaged bridge executable through `SCOPEGUARD_BRIDGE_COMMAND`.

The bridge exposes only the operations needed by the current milestones instead of leaking internal Go types. Python keeps dependencies at the standard library level for now; the dataclasses can be replaced or mirrored with Pydantic models when the public schema stabilizes.

### Gotchas & Rough Edges

The default Python transport launches `go run ./cmd/bridge`, so a packaged distribution should eventually point at a prebuilt bridge binary. RPC calls are serialized by one lock, which is deliberately simple but means one Python session does not issue overlapping commands. The current bridge uses a background context for operations; timeout and cancellation controls belong in a later API pass.

### How to Verify It

From the repository root:

```powershell
Set-Location .\core
go test ./...
Set-Location ..\python
python -m unittest discover -s tests -v
```

### Up Next

Add the Python finding iterator/plug-in hook so external consumers can stream typed findings without touching the Go bridge.

## [2026-12-01] Let Python consumers stream findings without entering the bridge

### What I Built

Milestone 4 adds `Session.stream_findings()` and its `iter_findings()` alias. Both yield the existing typed `Finding` objects, while an optional Python callback receives each finding as it is yielded. The new `integrations` package also provides `emit_findings()` and a `FindingConsumer` type alias for adapters that want to forward results to another tool.

The integration test now exercises all three paths: iterator consumption, per-finding callback forwarding, and a separate sink helper. The Go bridge protocol remains unchanged; future consumers can work entirely through the Python-facing finding contract.

### Why I Built It This Way (Trade-offs & Decisions)

The hook is deliberately Python-side. It avoids Go-to-Python callbacks and keeps the bridge’s serialized, opaque-handle boundary intact, while still giving LangChain-like tools a simple iterable of typed objects. The callback is optional and runs synchronously in the caller’s Python thread, making ownership and error behavior explicit.

`emit_findings()` accepts any iterable rather than only a list, so a future bounded or paginated source can use the same adapter. `Finding.to_prompt_context()` remains the normalization point for consumers that need concise prompt-safe text.

### Gotchas & Rough Edges

The current Go operation still collects the scan result before the Python iterator begins yielding, so this is a clean consumption hook rather than true wire-level streaming. A later telemetry milestone can replace the list-producing bridge operation with polling while preserving this Python interface. Callback exceptions intentionally propagate to the caller; silently swallowing them would make downstream delivery failures difficult to detect.

### How to Verify It

From the repository root:

```powershell
Set-Location .\core
go test ./...
Set-Location ..\python
python -m unittest discover -s tests -v
```

### Up Next

Harden the public schemas and transport packaging, then add bounded telemetry polling if true incremental delivery is required.
