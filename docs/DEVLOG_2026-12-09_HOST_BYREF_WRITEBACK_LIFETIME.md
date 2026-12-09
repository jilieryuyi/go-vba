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
- Added a deterministic regression test with a blocking Host reference Write callback. It verifies disposal is rejected while write-back is blocked, then succeeds after the callback and call transaction complete.

## Validation

The implementation and regression test are committed. Tests have not been executed in this environment. GitHub Actions runner allocation has repeatedly failed before any test steps; no Go test or race-detector pass is claimed.
