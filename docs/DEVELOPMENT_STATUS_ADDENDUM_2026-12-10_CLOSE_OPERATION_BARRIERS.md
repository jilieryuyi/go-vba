# Development status addendum — 2026-12-10 Close operation barriers

## Change

Expanded lifecycle coverage in `host_argument_transaction_lifecycle_test.go`:

- `TestPublicHostTransactionCloseWaitsForActiveRead` verifies Close does not enter the Host callback while an admitted Read remains active.
- `TestPublicHostTransactionCloseWaitsForActiveMutatingOperations` applies the same check to Stage, Commit, and Rollback.
- `waitForTransactionCloseRequest` synchronizes the assertion with the adapter publishing `closeRequested`; the test no longer relies solely on scheduler timing to infer that Close has started waiting.

The tests exercise the existing active-operation barrier. This increment does not change production lifecycle code.

## Commits

- `cb677e10a3ab2371cdd9977cc2a3030626c79774` — Stage/Commit/Rollback barrier tests.
- `67d74f24a6eeb1ef1b1f7ca0a0c0e7239560405f` — synchronize barrier assertions.

## CI

Workflow run `48490484854` completed with failure in both Go 1.23 jobs:
- Test (Go 1.23)
- Windows native Automation (Go 1.23)

As in the preceding runs, job-log retrieval is unavailable (the job log endpoint responds with `BlobNotFound`). No local execution, race-detector pass, or green CI result is claimed.

## Next

- Obtain actionable failure logs to distinguish a source regression from runner/setup failures.
- Add deterministic coverage for simultaneous Close waiters and Close retry after the underlying Host callback returns an error.
- Continue reviewing asynchronous cleanup registration: synchronous callbacks are covered by queue-drain tests, but registration from detached goroutines is not currently established as a supported contract.
