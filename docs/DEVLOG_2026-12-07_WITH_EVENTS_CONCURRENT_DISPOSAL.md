# Concurrent WithEvents callback/disposal regression (2026-12-07)

## Change

Added `internal/interpreter/class_with_events_callback_concurrent_disposal_test.go`.

The test holds a real callback lease in one goroutine while another goroutine starts disposal. It verifies that disposal invalidates callback admission but does not mark the instance disposed while the admitted callback is still running. After the callback releases its lease, a second disposal attempt must complete successfully.

This composes three lifecycle guarantees in one regression: callback admission, teardown invalidation, and deferred cleanup/retry.

## Verification

- Commit: `cf3952f28d0e10426dcb2304aa1fda9daa918064`.
- No test execution is claimed. CI/Race validation is still required.

## CI attempt

- Push workflow run `47782461130` was created for the callback/disposal regression commit, but both the Windows native Automation and Linux Go 1.23 jobs ended as failures with `steps: null`; no test-step output was produced. This is consistent with the repository's recent pre-runner failures and is not evidence of a source-level test failure.
- A rerun of the failed jobs was successfully requested. Results are pending; do not claim the regression passed until jobs actually execute.
