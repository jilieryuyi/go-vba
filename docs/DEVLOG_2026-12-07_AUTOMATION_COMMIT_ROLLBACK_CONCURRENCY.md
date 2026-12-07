# 2026-12-07 — Commit/Rollback terminal-state concurrency

## Coverage

Added `internal/runtime/automation_owned_reference_commit_rollback_concurrency_test.go`.

The regression pauses Commit inside the superseded cell owner's external Release callback, after Commit has published the staged value and made the transaction terminal. A concurrent Rollback must return without waiting for that callback and must not reverse or duplicate the committed operation.

The test checks that:
- Rollback rejects the already-terminal transaction while Commit cleanup is in flight;
- the committed cell value and version are observable before external cleanup finishes;
- the original owner is not released a second time by Rollback;
- the injected cleanup failure remains retryable; and
- retrying cleanup does not alter the committed cell value.

## Verification

The test is committed as regression coverage. Recent GitHub Actions jobs have failed before allocating runners (runner_id=0, no steps); execution of this test and the Go suite remains unverified.
