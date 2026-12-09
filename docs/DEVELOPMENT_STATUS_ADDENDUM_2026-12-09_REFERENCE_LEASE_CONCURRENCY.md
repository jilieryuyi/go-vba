# Development status addendum — concurrent class reference leases

Date: 2026-12-09

## Change

Added `class_instance_reference_lease_retry_concurrency_test.go` with two lifecycle regression tests.

### Retry after cleanup failure

A class field owns a Host-style object whose first `Close` fails transiently. The last reference lease decrements the instance count and starts disposal. The test verifies that:

- The failed lease remains open and retryable.
- Its decrement is committed exactly once (`references == 0`).
- A second `Close` retries disposal without decrementing again.
- The field cleanup callback runs once per actual attempt, and not again after final idempotent close.

### Independent leases closing concurrently

Two separately retained leases are closed from goroutines released by a shared start barrier. The test verifies that both decrements are accounted for, the final reference count is zero, only the last lease initiates instance disposal, and the owned field is closed exactly once.

## Validation

The files are committed to `main`. No local Go test or race-detector execution is claimed in this session.

## Next

Run the focused tests under the race detector in CI, then expand concurrency coverage to simultaneous explicit `ReleaseObject` and final-lease release, including a cleanup callback that reenters a different lease.
