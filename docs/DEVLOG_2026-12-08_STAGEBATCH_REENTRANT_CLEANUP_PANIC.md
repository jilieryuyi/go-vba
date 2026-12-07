# 2026-12-08 — StageBatch cleanup panic during callback re-entry

## Regression

Added `TestAutomationOwnedReferenceTransactionStageBatchCleanupPanicReentryQueuesDisplacedOwner` to `internal/runtime/automation_owned_reference_transaction_cleanup_test.go`.

The test constructs a nested cleanup sequence:

1. An active transaction already owns a staged reference.
2. A new StageBatch clones a candidate for a cell outside the transaction and is rejected during validation.
3. While the rejected candidate is being released, its callback re-enters StageBatch and replaces the transaction's previously staged reference.
4. The displaced staged owner cannot be released recursively because the outer cleanup pass owns the cleanup lock; it must be queued.
5. The callback then panics. Panic conversion must preserve the original cause and the cleanup-panic classification.
6. RetryCleanup must release the failed rejected candidate and the displaced staged owner in reverse acquisition order, without losing either obligation.
7. Rollback must finally release the reentrantly staged replacement.

Expected callback sequence:

```text
rejected-candidate
rejected-candidate
initial-staged
reentrant-staged
```

This covers the interaction between panic recovery, StageBatch re-entry, cleanup-lock deferral, pending-order bookkeeping, and terminal rollback.

## Commit

- `94d7f6c4` — add StageBatch cleanup panic/re-entry regression.

## Verification

The test is committed but not executed. No gofmt, focused test, full suite, race detector, vet, or Windows/amd64 result is claimed.

## Next

- Run the focused regression and inspect actual failure output.
- Run the full Go 1.23 Linux and Windows matrix, race detector, and vet.
- If green, move to end-to-end VBA error propagation through the Host Adapter rather than adding more isolated cleanup permutations.
