# Host ByRef recovery panic queue preservation

Date: 2026-12-09

## Regression coverage

Added a focused recovery-queue test for a Host reference whose restore callback panics once.

The test verifies that:

- the panic is converted to HostByRefCompensationPanicError with the correct argument index;
- the task whose callback panicked remains retained and is classified as failed/panic;
- later tasks that were selected but not yet attempted remain pending with zero attempts;
- queue statistics reflect the mixed failed/pending state;
- a subsequent retry completes both restores and clears the queue.

This protects the retry boundary from losing unattempted obligations or replaying callbacks that completed before a panic.

## Verification

The test was added to the repository. This workflow did not execute Go tests; CI must run gofmt, go test ./..., and go vet ./... before the regression is considered verified.
