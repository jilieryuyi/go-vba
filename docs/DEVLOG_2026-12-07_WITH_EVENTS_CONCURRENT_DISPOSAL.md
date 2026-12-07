# Concurrent WithEvents callback/disposal regression (2026-12-07)

## Change

Added `internal/interpreter/class_with_events_callback_concurrent_disposal_test.go`.

The test holds a real callback lease in one goroutine while another goroutine starts disposal. It verifies that disposal invalidates callback admission but does not mark the instance disposed while the admitted callback is still running. After the callback releases its lease, a second disposal attempt must complete successfully.

This composes three lifecycle guarantees in one regression: callback admission, teardown invalidation, and deferred cleanup/retry.

## Verification

- Commit: `cf3952f28d0e10426dcb2304aa1fda9daa918064`.
- No test execution is claimed. CI/Race validation is still required.
