# Variable completed clone-cleanup handoff — 2026-12-10

## Finding

The Environment-level `retainPendingCloneCleanup` rejects a stale error when its shared `PendingObjectReferenceCleanup` handle is already complete. The Variable-level equivalent previously only deduplicated handles already present in its local set. If another owner had completed the shared handle before a wrapped error reached the Variable, that stale handoff could recreate a queue entry and set marker for work that no longer existed.

## Change

Updated `(*variable).retainPendingCloneCleanup` in `internal/interpreter/environment.go` to inspect `pending.Status()` and ignore completed handles before creating or appending the local dedup marker.

Added `internal/interpreter/variable_completed_clone_cleanup_handoff_test.go`:
- generate a real partial clone rollback handle whose first Release fails;
- hand it to a Variable and retry it to completion;
- propagate the original wrapped error again, simulating a delayed second owner;
- assert neither the queue nor the dedup set is resurrected and the Variable reports no pending obligation.

## Validation

Committed regression coverage; no claim of test execution. CI runner evidence has been unavailable in recent push workflows. Required follow-up: gofmt, focused test, full Go 1.23 suite, race detector, and vet.
