# Active class procedure invocation disposal barrier

## Finding

Class disposal previously guarded reference leases, Host ByRef recovery, and event callbacks, but ordinary class procedure execution had no explicit activity lease. A concurrent `ReleaseObject` or final-reference release could therefore begin tearing down the instance while a VBA procedure was still executing against its fields and procedure Static state.

## Change

- Added `activeInvocations`, protected by the class instance `referenceMu`.
- Added `beginInvocation` / `endInvocation` and integrated them into `invokeBound`. The lease covers procedure execution and temporary ByRef argument cleanup.
- Both explicit `dispose` and the reference-release `finishDispose` path reject teardown with `ErrClassInstanceInvocationsInProgress` while active calls remain. The guard is rolled back so callers can retry after the last invocation exits.
- Preserved the internal `Class_Terminate` invocation path during disposal.
- Added regression tests for nested invocation counts, retry after all calls exit, and the termination callback exception.

## Semantics

This is a non-blocking disposal barrier: disposal does not wait for an in-flight method, avoiding deadlocks when a method itself requests release. The caller receives a typed retryable error and can retry after the method returns. It does not introduce automatic reference-counted destruction or change the Office-kernel integration boundary.

## Validation

The source, tests, and docs are committed. They have not been executed in this environment. GitHub Actions continues to fail before runner allocation (`runner_id=0`, no steps), so no passing `go test ./...` or `go test -race ./...` result is claimed.


## Follow-up review — narrow Class_Terminate admission

A review found that allowing any invocation whenever the instance-wide `terminating` flag was set could admit an unrelated external call during the Class_Terminate window. The bypass is now an explicit per-call permit passed only by the disposal path into `invokeBoundWithTerminationPermit`. Ordinary invocations remain rejected while disposal is active, even while `Class_Terminate` is running. The regression test now asserts both sides of this boundary.


The termination bypass is represented by a dedicated private entry point (`beginTerminationInvocation`) rather than a variadic boolean on the ordinary invocation API. This makes the exceptional lifecycle path explicit at call sites and keeps normal invocation admission closed by default.
