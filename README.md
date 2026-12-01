# Martingale
Martingale is a concurrency-aware security testing library for authorized security audits, staging validation, and resilience engineering.

It is designed to uncover failures that remain invisible during ordinary functional testing or low-volume security scans: race conditions, broken idempotency, state inconsistencies, and error disclosures that appear only when an application is under contention.

Martingale combines a concurrent Go execution engine with a clean Python API. The Go core generates controlled request pressure and runs security probes; the Python layer provides session lifecycle management, typed findings, and integration hooks for downstream analysis and automation.

> Martingale is intended for systems you own or are explicitly authorized to test. Always use the safety controls and test against staging or isolated environments whenever possible.

## The problem

Performance testing and security testing traditionally observe different operating conditions:

- Load-testing tools measure throughput, latency, saturation, and availability under traffic, but usually do not verify security invariants.
- DAST tools inspect application behavior for security weaknesses, but commonly probe sequentially while the system is calm.
- Unit and integration tests validate expected flows, but rarely reproduce the timing and contention required to expose state races.

This creates a blind spot. A system may behave correctly for one request at a time and still fail when several requests reach the same state transition together. Examples include:

- A payment, redemption, or inventory operation being accepted more than once.
- A rate limiter degrading or failing open during a traffic spike.
- Authentication or session state becoming inconsistent across concurrent requests.
- A panic path exposing stack traces, SQL errors, secrets, or internal file paths only under stress.
- Error handling changing in ways that reveal sensitive implementation details during resource exhaustion.

Martingale addresses this gap by comparing calm baseline behavior with behavior observed during a controlled concurrency wave.

## Martingale and chaos engineering

Chaos engineering is the disciplined practice of introducing controlled stress or failure conditions to learn whether a system remains within its expected safety boundaries. Martingale applies that mindset to security invariants.

The goal is not simply to make a service slow or unavailable. The goal is to ask questions such as:

> Does this security property still hold when the application is processing several equivalent requests at the same time?

The current workflow is:

```text
Calm baseline
    |
    v
Controlled concurrency wave
    |
    v
Security probe and response collection
    |
    v
Baseline-versus-stress comparison
    |
    v
Typed security finding
```

This makes Martingale a security-focused chaos-testing tool: experiments are bounded, targets are explicitly allowlisted, cancellation is propagated, and ordinary performance degradation is separated from actual invariant violations.

## What it currently provides

### Go core

- Context-aware baseline HTTP execution.
- Bounded goroutine worker pools with reusable HTTP transports.
- Explicit target hostname allowlisting.
- Clean cancellation through `context.Context`.
- Barrier-synchronized concurrency waves.
- Idempotency/race detection for concurrent state-changing requests.
- Stress-only error-leak detection using configured sensitive markers.
- Baseline-versus-stress differential findings.
- Local test-server coverage using Go `httptest.Server` fixtures.

### Python API

- Context-managed `Session` objects.
- Opaque numeric handles for Go-side session state.
- JSON-lines RPC boundary with no retained cross-language pointers.
- Typed `Baseline` and `Finding` results.
- `stream_findings()` and `iter_findings()` consumption hooks.
- Optional Python-side finding callbacks and sink adapters.
- `Finding.to_prompt_context()` for downstream agent or analysis workflows.

## Architecture

```text
martingale/
├── core/
│   ├── cmd/bridge/              # Local JSON-lines bridge
│   ├── internal/
│   │   ├── bridge/              # Opaque handle registry and session operations
│   │   ├── diff/                # Baseline-versus-stress finding logic
│   │   ├── orchestrator/        # Baseline HTTP runner
│   │   ├── probes/              # Concurrency-aware security checks
│   │   └── swarm/               # Bounded concurrent HTTP worker pool
│   └── go.mod
├── python/
│   ├── scopeguard/              # Current Python package namespace
│   │   ├── _ffi.py              # JSON-RPC subprocess transport
│   │   ├── integrations/        # Finding consumers and adapters
│   │   ├── models.py            # Typed Python result models
│   │   └── session.py           # Public Session API
│   ├── tests/
│   └── pyproject.toml
└── docs/
    └── ENGINEERING_LOG.md       # Human-readable engineering journal
```

The boundary follows four important rules:

1. Python receives only an opaque `uint64` session handle.
2. Go retains all engine state behind a mutex-protected registry.
3. Data crosses the boundary as serialized JSON rather than memory pointers.
4. Bridge operations recover panics and return structured errors instead of terminating the Python process.

## Quick start

### Requirements

- Go 1.22 or newer.
- Python 3.9 or newer.
- A local or staging HTTP target that you are authorized to test.

### Run the Go tests

```powershell
Set-Location .\core
go test ./...
```

### Run the Python integration tests

```powershell
Set-Location .\python
python -m unittest discover -s tests -v
```

### Use the Python session API

```python
from scopeguard import Session

with Session(
    "http://127.0.0.1:8080/health",
    allowed_hosts=["127.0.0.1"],
) as session:
    baseline = session.baseline()

    for finding in session.stream_findings(
        "/srv/internal/secret.go",
        concurrency=4,
    ):
        print(finding.to_prompt_context())
```

The default development transport starts the bridge with `go run ./cmd/bridge`. Production packaging should provide a prebuilt bridge executable through the `SCOPEGUARD_BRIDGE_COMMAND` configuration described in the engineering log.

## Safety model

Martingale is a defensive testing tool, not an unrestricted traffic generator. The current design includes:

- Mandatory explicit target hostname allowlisting.
- Configurable worker concurrency limits.
- Context-based cancellation.
- Local test fixtures for verification.
- No implicit scanning of external targets.
- No requirement for Go-to-Python callbacks or retained Python memory pointers.

Before running an experiment, confirm that you have written authorization, understand the target’s rate and traffic limits, and have a rollback or recovery plan. Prefer isolated staging systems over production environments.

## Current status

The initial four milestones are implemented:

1. Go baseline runner and cancellable worker pool.
2. Differential concurrency probes.
3. Python bridge and typed session API.
4. Python finding iterator and integration hooks.

The implementation is an early foundation rather than a finished production distribution. The main follow-up areas are transport packaging, richer timeout and cancellation controls, structured probe evidence, true incremental telemetry polling, broader probe coverage, and race-detector verification in a cgo-enabled amd64 environment.

See [docs/ENGINEERING_LOG.md](docs/ENGINEERING_LOG.md) for implementation decisions, test commands, rough edges, and the next engineering steps.

## Roadmap

- Add rate-limit resilience probes.
- Add structured telemetry and bounded event polling.
- Reuse the swarm transport configuration in all probe executions.
- Support richer allowlist policies where appropriate, including ports and controlled network ranges.
- Add HTTP/2 and WebSocket transport coverage.
- Package and distribute the bridge executable.
- Expand typed reports and downstream integrations.
 
