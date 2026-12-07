# 2026-12-07 — staged-owner acquisition sequence and transfer cleanup

## Additional ownership audit

The previous pass confirmed that staged values had sequence metadata only after they became cleanup candidates. That left a lifecycle gap: a staged owner could remain in the transaction for a while, then be detached by Rollback/Commit after newer cleanup obligations had already received sequence numbers.

## Production change

File: `internal/runtime/automation_owned_reference.go`.

- `Stage` now assigns a cleanup sequence immediately after cloning the candidate and acquiring `tx.mu`, before any rejection path or staged-state publication.
- `StageBatch` assigns each candidate's sequence immediately after its clone succeeds. The batch's deterministic cell ordering therefore also determines candidate acquisition order.
- A staged candidate keeps that sequence while transaction-owned. If rejected or later detached, cleanup reuses the existing sequence.
- When Commit publishes a staged owner into `cell.owner`, it deletes the transaction's sequence metadata for that owner. Ownership has left the transaction; the cell is now solely responsible for its lifetime.
- The existing close helpers remain idempotent, so no duplicate sequence is allocated during cleanup.

## Regression test

File: `internal/runtime/automation_owned_reference_stage_transfer_order_test.go`.

Test: `TestAutomationOwnedReferenceCommitClearsStagedCleanupSequence`.

It verifies:
1. Stage assigns a sequence to the private candidate.
2. Commit transfers that owner to the cell and clears transaction metadata.
3. The cell continues to own the cloned object after Commit.
4. Closing the cell releases the cloned reference exactly once; the caller's source wrapper is not closed.

## Commits

- `77b418aa41acf34a7eeae55346405c53e39a2483` production change.
- `f04f7f18c71d2d35a9fada7a2bb00bd0ab7ad00f` initial test.
- `3f9632f43e1659c3b6f42d35f283af09231f998f` strengthened test.

## Verification

No local Go compiler/test/race/vet run was performed. CI execution status must be checked separately; runner allocation failures are not test results.

## Next audit

Continue tracing cell and transaction cleanup ownership boundaries, especially:
- transaction snapshot cleanup versus replaced cell-owner cleanup;
- multiple concurrent transactions holding independent snapshots of the same cell;
- metadata removal on Commit conflict, Rollback, and StageBatch partial failures;
- whether a closed transaction can retain sequence entries after all pending obligations have been drained.
