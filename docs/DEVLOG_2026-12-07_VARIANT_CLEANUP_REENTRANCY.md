# Variant cleanup drain reentrancy and concurrency — 2026-12-07

Added `internal/runtime/variant_cleanup_drain_concurrency_test.go`.

- `TestVariantCleanupDrainRejectsReentrantDrain` gives a retained Host lease a Release callback that re-enters the same cleanup state. The nested drain must return `ErrObjectReferenceReleaseInProgress`; the failed lease remains pending and a later retry succeeds.
- `TestVariantCleanupDrainSerializesConcurrentDrains` blocks the first lease Release callback and starts eight competing drain attempts. Every contender must be rejected while the first drain owns the batch; the lease is released exactly once and the queue is empty after completion.

The tests exercise the container-level cleanup queue, not only the leaf `objectReferenceCloseState`. They also verify that a reentrant attempt does not discard the pending Variant.

Code commit: `a502ee7203df8a890e94dd205a13a2a1795153d7`.

Runner-backed validation is pending. The repository's recent Actions runs still report failed jobs without step metadata or retrievable logs; this does not establish that the Go test suite ran.
