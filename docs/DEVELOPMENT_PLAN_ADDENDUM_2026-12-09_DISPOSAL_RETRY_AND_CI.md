# Development plan addendum — 2026-12-09: disposal retry and Actions diagnostics

## P0 — Diagnose GitHub Actions before-runner failures
- Recent jobs finish in roughly one second with no runner name and no steps.
- Inspect check-run annotations, Actions service/repository availability, and runner provisioning.
- Restore actionable CI feedback before using CI results as a code-quality signal.

## P1 — Concurrent disposal retry
- Added `TestConcurrentRetriesOfPartiallyDisposedClassInstanceAreSerialized`.
- Verify one retry owns the cleanup callback while a competing caller receives `ErrClassInstanceDisposalInProgress`.
- Run under `go test -race` when a runner is available.

## P1 — Context shutdown interleaving
- Block a class field Close callback while another goroutine calls `EvaluationContext.Close`.
- Assert the context does not advance dependent teardown while an instance is disposing.
- Verify a later Close completes after the callback and instance cleanup finish.

## P1 — Registry and retry reachability
- Build a multi-node class cycle with multiple failed field cleanups.
- Verify every incompletely disposed instance remains in the context registry.
- Verify completed peers are removed once and failed peers remain registered until retry succeeds.

## Current state
- Cycle cleanup tests are formatted and committed.
- Concurrent retry test added in `internal/interpreter/class_concurrent_dispose_retry_test.go`.
- Full Go tests remain unverified because Actions jobs have not reached runner steps in the observed runs.
