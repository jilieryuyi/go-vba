# Resume recovery preserves With receiver cells atomically

Date: 2026-12-07

## Change

Extended `internal/interpreter/resume_state_atomic_test.go` (commit `e2b39001`) to cover both halves of the saved With receiver state:

- An invalid `Resume <label>` must preserve the saved With value stack and its corresponding cell stack, including the original cell identity.
- A valid `Resume <label>` must discard both stacks, not just the value stack.

This closes a gap in the atomic recovery ownership assertions: With values and assignable cells are a paired execution resource. Verifying only the value stack could miss a stale cell reference that survives a failed or completed recovery transfer.

## Verification

No local Go test or gofmt result is claimed. GitHub Actions has repeatedly failed before job steps are allocated; a runner-backed result is still required.
