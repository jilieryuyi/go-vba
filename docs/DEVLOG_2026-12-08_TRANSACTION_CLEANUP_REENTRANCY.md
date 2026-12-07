# 2026-12-08 — Owned transaction cleanup re-entry

## Regression added

Added `internal/runtime/automation_owned_reference_transaction_cleanup_test.go` with `TestAutomationOwnedReferenceTransactionReentrantStageDuringCommitQueuesCleanup`.

The test drives a transaction through Commit while an old owner's external Release callback is blocked. During that callback:

1. A second goroutine calls `RetryCleanup`; it must return promptly instead of waiting behind the active callback.
2. `LifecycleStatus` must preserve the committed business outcome while reporting cleanup as incomplete.
3. The Release callback re-enters `Stage` after Commit has closed the transaction. The rejected staged owner must be queued rather than released concurrently or lost.
4. After Commit's active cleanup pass finishes, a later `RetryCleanup` must release the queued owner exactly once and transition lifecycle cleanup status to complete.

The regression intentionally distinguishes transaction outcome from cleanup completion: the commit remains committed even though a late rejected Stage still requires cleanup.

## Commits

- `3cfb1ef9` — initial test-file creation (superseded by the corrected contents).
- `54bd98ce` — transaction cleanup re-entry test.
- `e74690c1` — closure-scope correction.

## Verification

Not executed. No gofmt, focused tests, full suite, race detector, vet, or Windows/amd64 build is claimed. The shared helper `closeDuringRetryReference` is defined in the existing cell cleanup regression test file in the same package.

## Next

- Add a retry-failure variant for the reentrantly queued owner and verify stable acquisition ordering with both owner and clone-scope cleanup.
- Audit concurrent Commit/Rollback terminal-state arbitration and transaction cleanup queues for duplicate ownership.
- Obtain actionable Linux and Windows CI logs before treating any test as verified.
