# Commit outcome survives cleanup retry

Date: 2026-12-07

Added `internal/runtime/automation_owned_reference_commit_outcome_retry_test.go`.

The test stages a scalar replacement, then injects a one-time failure into the superseded cell owner's Release callback. It asserts:

- Commit returns `AutomationOwnedReferenceCommitCleanupError` while the cell publication has already completed.
- LifecycleStatus remains (Committed, false) while cleanup is pending.
- The published VT_I4 value and cell version remain unchanged at 42 and 1.
- Repeated Commit and Rollback are rejected.
- RetryCleanup completes the old-owner obligation; LifecycleStatus becomes (Committed, true).
- The cleanup callback ran exactly twice (one failed attempt, one successful retry), and pending owner/order tracking is empty.
- A post-retry read still observes the same value and version, proving cleanup retry did not publish a second time.

No production change was required: the existing Commit terminal transition and retry path are now covered symmetrically with the Rollback outcome regression.

Validation: no local Go toolchain was available. CI must execute the test; runner allocation failures with zero steps are not test results.
