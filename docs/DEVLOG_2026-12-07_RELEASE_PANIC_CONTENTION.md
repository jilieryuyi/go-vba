# Release panic recovery and contention stress — 2026-12-07

Extended `internal/runtime/object_reference_close_state_concurrency_test.go` with two cases:

- `TestObjectReferenceCloseStateRemainsRetryableAfterReleasePanic`: a Release callback panics; the exact panic value propagates, the in-progress flag is reset, a later Release retry succeeds, and subsequent Close remains idempotent.
- `TestObjectReferenceCloseStateConcurrentContendersNeverDoubleRelease`: twelve goroutines race to close the same reference while the first Release callback is deliberately blocked. Every contender must observe `ErrObjectReferenceReleaseInProgress`; only the original callback may run.

The contention test uses a start barrier and channels to make the overlap deterministic. It does not rely on sleep-based scheduling.

Commit: `29aaa8f69c03d38421b1b5d3d8fafc247614ef37`.

Runner-backed validation is still pending; recent GitHub Actions runs have failed without step metadata or retrievable logs.
