# Cross-class cleanup panic recovery

Date: 2026-12-07

## Regression coverage

Added `internal/runtime/automation_owned_reference_cross_class_panic_retry_test.go`.

The tests combine cross-class reentrant enqueue with a panic in the currently executing cleanup callback:

- OwnedValue callback enqueues Clone Cleanup, then panics on its first attempt.
- Clone Cleanup callback enqueues OwnedValue, then panics on its first attempt.

Both cases assert that the panic is returned with `ErrAutomationResourceCleanupPanicked` classification and its original error cause, both obligations remain pending, and the next retry drains them in shared reverse-acquisition order. Successful callbacks are not repeated.

## Production assessment

The resource scope already converts cleanup callback panics into classified errors and retains unfinished resources. The transaction retry loop treats those errors as failed obligations and merges them back into the appropriate queue. This change adds cross-layer regression coverage; no production change was justified by the inspected implementation.

## Validation

No local Go toolchain execution was available. GitHub Actions results must be inspected for runner allocation before interpreting a failed run as a code failure.
