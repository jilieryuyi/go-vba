# Variable clone-cleanup batch panic handoff — 2026-12-10

## Scope

Added `internal/interpreter/variable_clone_cleanup_batch_panic_handoff_test.go` to close a regression-coverage gap in the Variable-level retry queue.

## Covered behavior

The test creates two real partial clone rollback handles. The first handle's Release callback fails during initial rollback. On its retry, the callback:
- re-registers the same active handle (must deduplicate);
- registers a distinct second handle;
- panics.

Assertions verify panic conversion to a retryable error, retention of both obligations, FIFO restoration of the older handle ahead of reentrant work, correct dedup-set cardinality, exact retry counts, and complete queue/set drain on the next pass.

This complements the existing Variable stale-completed-handle fix and the Environment/Context detached-batch panic regressions.

## Validation

Committed only; no test execution is claimed. Required: gofmt, focused test, full Go 1.23 suite, race, and vet.
