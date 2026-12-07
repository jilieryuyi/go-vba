# 2026-12-07 — Host For Each Enumerator Lifecycle

## Runtime contract

Added the optional `runtime.EnumeratorCloser` interface:

```go
type EnumeratorCloser interface {
    Close() error
}
```

The existing `runtime.Enumerator` interface remains unchanged. Arrays and
legacy Host enumerators therefore require no implementation changes. A Host
adapter that owns an external cursor, COM enumerator, file handle, or similar
resource may implement the optional closer. Its Close method should be
idempotent and safe to retry after an error.

## Interpreter behavior

The Host-backed For Each execution path now:
- closes an optional closer on normal exhaustion;
- closes it on direct Exit For;
- closes it when a resumed body continuation consumes Exit For;
- retains a retryable cleanup callback when iteration, assignment, or body
  execution fails, so an abandoned recovery path can still be cleaned during
  EvaluationContext.Close;
- retries a failed terminal Close during context teardown.

The exact enumerator remains alive while a Resume continuation is pending.
The interpreter does not close it merely because a VBA error was raised.

## Regression coverage

Added tests for:
- normal exhaustion and Exit For both closing exactly once;
- failed Close being retained and retried by EvaluationContext.Close.

The existing Host-backed nested Exit For and GoSub tests continue to cover
which loop owns the exit and whether the enumerator advances past that point.

## Verification

GitHub Actions has repeatedly failed before runner allocation (zero workflow
steps). No Go test pass is claimed until a runner executes the Go 1.23 suite.

## Resume behavior for release failures

A failed terminal `Close` is itself a resumable loop-boundary failure. The
interpreter now saves a loop continuation that retries only `Close`; it does
not re-evaluate the collection expression, call `VBAForEach` again, or replay
the already completed loop body. `Resume Next` skips that cleanup error while
the context retains the failed release callback for teardown.

Regression coverage now includes both paths:
- `Resume` retries the failed Close exactly once without replaying loop work.
- `Resume Next` advances past the completed loop and leaves the failed Close
  obligation for `EvaluationContext.Close`.
- Transient `Next` errors verify the enumerator remains open across both
  `Resume` and `Resume Next`, then closes exactly once after exhaustion.

## Cleanup ownership

Enumerator cleanup retries now use a dedicated
`pendingEnumeratorCleanup` queue on EvaluationContext rather than sharing
the Host ByRef lease queue. This keeps error reporting and ownership explicit
and lets context teardown retry enumerator resources independently.

## Nested enumerator ownership and teardown order

Added nested Host-backed For Each coverage for both normal completion and an
inner Exit For. Each inner enumerator must close exactly once while the outer
enumerator remains usable; the outer enumerator closes only after its own
iteration completes.

A second regression makes the inner enumerator's first Close fail. The outer
loop then unwinds with its own cleanup obligation retained. Context teardown
retries in acquisition-stack order (inner before outer), and removes both
obligations after successful release.

## GoSub boundary and adapter contract

Added a procedure-level regression in which a nested GoSub issues Exit For
from an inner Host-backed loop. The test verifies that only the inner
enumerator is closed for each outer iteration, the outer enumerator continues
to exhaustion, and GoSub/resume state does not leak.

The Host Adapter guide now documents the internal For Each provider contract:
per-loop enumerator ownership, stable exhaustion, optional retry-safe Close,
Resume preservation, nested release order, and the distinction between this
internal protocol and the root package's public API.
