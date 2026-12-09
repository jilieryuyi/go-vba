# Development status addendum — Class invocation admission

Date: 2026-12-10

## Change

Added `TestClassInvocationAdmissionSeparatesDisposalAndTerminationPermit` to lock down the admission contract at the class-instance invocation boundary.

The regression verifies three distinct states:

1. Once disposal is admitted, ordinary invocations are rejected with `ErrObjectDisposed` and do not increment `activeInvocations`.
2. While `Class_Terminate` is active, an external/Host caller cannot borrow the termination exception; only the explicit termination-permitted entry point can enter.
3. The internal class call frame may make nested ordinary calls during termination.

This complements the Static admission tests: the Static registry may admit first-touch storage under the termination permit, but invocation admission remains the gate that prevents unrelated callers from entering a tearing-down instance.

## Commit

- `f795ef80c05baa35f4a95bec20b99ad93a917158` — invocation admission lifecycle regression.

## Verification status

The test is committed but has not been executed by a Go runner. Recent Actions runs have failed before runner allocation (`runner_id=0`, no steps). Do not interpret those runs as source-level test failures or passing checks.

Required validation remains:

- `gofmt`
- focused interpreter tests
- `go test ./...`
- `go test -race ./...`
- `go vet ./...`
- Windows native Automation tests

## Next audit

Continue checking that public Host member entry points acquire invocation admission before any state-dependent lookup, and that nested dispatch cannot accidentally convert an external call into an internal termination call. Preserve the existing single-threaded EvaluationContext contract; this change does not claim context-wide concurrent execution safety.


## Additional regression: disposal waits for active invocations

Added `TestClassDisposeDefersOneShotTerminateUntilActiveInvocationDrains`.

The test holds an invocation admission open, requests explicit object release, and verifies that disposal returns `ErrClassInstanceInvocationsInProgress` without consuming the one-shot `Class_Terminate` callback or marking the instance disposed. After the invocation drains, a second release must run termination exactly once and complete disposal.

This captures the lifecycle handoff contract at the public `EvaluationContext.ReleaseObject` boundary, rather than testing only the lower-level admission counter.

Commit:

- `9df15cab4e970dafeef470ec478f23edbffe2052` — active invocation disposal regression.
