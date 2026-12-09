# Host ByRef write-back lifetime barrier

## Finding

The class procedure invocation lease previously covered `invokeBound` only. For host-facing calls with caller-owned ByRef references, `invokeNamedProcedure` performs additional work after `invokeBound` returns:

- publish staged values to Host references;
- compensate already-published references after a later write fails;
- acquire and register recovery leases/tasks when compensation fails;
- publish updated argument snapshots to the adapter.

That left a lifecycle gap: disposal could begin after the VBA body returned but while a Host callback was still writing or rolling back a ByRef argument.

## Change

- `invokeNamedProcedure` now acquires an outer active invocation lease at entry and releases it only after the complete Host call transaction returns.
- The inner `invokeBound` lease remains in place. The nested count is intentional: it protects the VBA procedure body independently, while the outer lease extends protection through Host publication and compensation.
- A disposal attempt during Host ByRef publication returns the existing retryable `ErrClassInstanceInvocationsInProgress` and leaves instance fields intact.
- Added deterministic regression tests with blocking Host callbacks for both successful ByRef publication and rollback compensation. They verify disposal is rejected during either callback, instance fields remain intact, the original Host value is restored on compensation, and disposal can be retried after the full transaction completes.

## Validation

The implementation and regression test are committed. Tests have not been executed in this environment. GitHub Actions runner allocation has repeatedly failed before any test steps; no Go test or race-detector pass is claimed.


The compensation regression also exercises the failure path: the first Host publication fails, the compensating restore blocks, and disposal remains rejected until that restore finishes.
