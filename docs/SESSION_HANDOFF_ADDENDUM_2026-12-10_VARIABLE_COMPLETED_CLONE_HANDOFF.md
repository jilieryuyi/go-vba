# Session handoff — Variable stale completed clone cleanup (2026-12-10)

## Finding and fix

Audited Variable-level clone rollback ownership against the Environment-level contract. Found that `(*variable).retainPendingCloneCleanup` did not reject a completed shared rollback handle. A delayed propagation of the original wrapped error could therefore resurrect a phantom Variable queue entry after another owner had already completed that handle.

Updated `internal/interpreter/environment.go` to check `PendingObjectReferenceCleanup.Status()` and ignore completed handles before touching the local dedup set or queue.

Added `internal/interpreter/variable_completed_clone_cleanup_handoff_test.go`. It creates a real partial clone rollback, completes it through Variable retry, then replays the stale wrapped error and asserts queue/set remain empty.

## Commits

- `b2d1bdf` — ignore completed Variable clone-cleanup handoffs.
- `0aac00a` — regression test for stale completed handoff.
- `a381f82` — development log.
- `fd82943` — README link.

## Validation

The regression test is committed but has not been executed here. Do not report it as passing. Required: gofmt, focused test, full Go 1.23 tests, race, and vet.

## Next work

- Audit variable-level pending object-value cleanup for equivalent stale/reentrant ownership edge cases.
- Check cross-owner handoff between Variable, Environment, and EvaluationContext for a handle that completes while another owner still retains a reference.
- Then move to StageArray + nested UDT transactional clone/rollback integration, including object-bearing fields and retry behavior.

Architecture constraint: GoVBA implements the VBA language runtime; it must not duplicate the user's existing Go Office kernel. Future Office integration is through an adapter.
