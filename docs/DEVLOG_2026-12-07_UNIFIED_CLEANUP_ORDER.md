# Unified transaction cleanup ordering

Date: 2026-12-07

## Change

Transaction-owned values and clone rollback scopes now share one monotonically increasing cleanup sequence.

- Added `pendingCloneOrder` and `assignCloneCleanupOrderLocked`.
- Clone rollback obligations receive a sequence when first enqueued.
- `RetryCleanupStatus` snapshots both queues into one work list and closes it in descending sequence order (LIFO).
- Successful obligations discard their sequence; failed obligations retain it across retries.
- Clone cleanup deduplication remains pointer-identity based.

This removes the previous fixed policy that always retried every clone scope before every owned value, even when that contradicted actual acquisition order.

## Regression

`internal/runtime/automation_owned_reference_mixed_cleanup_order_test.go` queues a clone rollback obligation before a later owned-value obligation, injects one transient failure into each callback, and verifies that both the initial pass and retry pass release owner then clone (reverse acquisition order).

## Validation

No local Go toolchain execution was available. The change still requires gofmt, compilation, unit tests, and race tests in a runner-backed environment.
