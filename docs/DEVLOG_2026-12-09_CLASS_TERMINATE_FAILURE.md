# P10-16 — Class_Terminate failure classification

Date: 2026-12-09

## Change

Added exported `ErrClassTerminateFailed` in the interpreter package. A failure returned by the one-shot `Class_Terminate` callback is now wrapped with this sentinel while preserving the original callback error in the error chain.

The sentinel is deliberately distinct from `ErrClassInstanceCleanupPending`:

- `ErrClassTerminateFailed`: the lifecycle callback ran and failed; it is not invoked again.
- `ErrClassInstanceCleanupPending`: instance-owned resources remain and disposal must be retried.
- `ErrHostCleanupPending`: pre-class Host cleanup obligations remain and must be retried before class teardown.

The disposal path still attempts field, Static-local, WithEvents, and temporary argument cleanup after a termination callback error. A successfully disposed instance is unregistered even though the caller receives the callback error.

## Regression coverage

Added two tests:

- `TestClassTerminateFailureIsIdentifiableAndOneShot`: explicit `ReleaseObject` reports both the sentinel and original callback error, completes instance cleanup, and does not call the callback again on repeated release.
- `TestEvaluationContextCloseReportsClassTerminateFailureWithoutRetryingCallback`: context teardown reports the same classification, retains a retryable context state for the returned error, and the next `Close` completes without re-running `Class_Terminate`.

## Commits

- Sentinel and error wrapping: `541e0ed`
- Explicit-release regression: `8a08819`
- Context-close regression: `3fd40d9`

## Verification

Source and test files were read back from the default branch after the commits. No test execution or CI result is available in this session. Run `go test ./internal/interpreter`, `go test ./...`, `go test -race ./...`, and `go vet ./...` before marking this batch verified.
