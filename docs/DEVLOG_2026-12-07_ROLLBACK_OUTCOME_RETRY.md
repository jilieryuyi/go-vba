# Rollback outcome survives cleanup retry

Date: 2026-12-07

Added `internal/runtime/automation_owned_reference_rollback_outcome_retry_test.go`.

The regression constructs a transaction with one private snapshot owner whose cleanup fails once and then succeeds. It verifies:

- Rollback returns the transient cleanup error while transitioning business state to RolledBack.
- LifecycleStatus reports (RolledBack, false) while cleanup remains pending.
- Repeated Rollback and Commit are rejected and cannot change the terminal outcome.
- RetryCleanup completes the original obligation without changing RolledBack.
- LifecycleStatus then reports (RolledBack, true), and pending owner/order tracking is empty.

This explicitly separates transaction business outcome from cleanup completion. No production change was needed: the existing terminal-state transition and retry behavior satisfy the tested contract.

Validation: Go tests were not executed locally because no Go toolchain is available in this environment. GitHub Actions runner allocation has previously failed before job steps; check a fresh run before drawing conclusions.
