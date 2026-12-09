# Development log — partial owner acquisition and panic-safe rollback

Date: 2026-12-10

## Change

Continued the owner-token and nested interface projection audit. This batch closes two ownership gaps in the generic Variant clone transaction.

1. When a token-aware owner returns both a non-nil lease and an error, the clone transaction now registers that partial lease with the receiving owner token before rollback. If owner admission has already closed and token registration fails, the raw lease is still retained by the transaction for rollback, and both errors are preserved.
2. The top-level clone transaction now uses an independent completion flag. A `panic(nil)` during a retain callback can no longer bypass transaction rollback under `GODEBUG=panicnil=1`.
3. Rollback's panic-to-error adapter also uses a completion flag. A release callback that panics with nil is now treated as a failed cleanup, not as a successful release; the obligation remains in `PendingObjectReferenceCleanup` for retry.

## Regression coverage

- `TestCloneOwnedObjectReferencesForTracksPartialRetainUntilRollbackRetry`: failed partial release remains counted by the receiving owner token until retry succeeds.
- `TestNestedExternalInterfaceViewsPreserveOwnerTokenIdentity`: nested projections forward the exact same token to the underlying Host and release once.
- `TestCloneOwnedObjectReferencesRollsBackAfterRetainPanicNil`: panic(nil) during acquisition still rolls back earlier acquisitions and preserves pending cleanup.
- `TestCloneOwnedObjectReferencesPreservesNilPanicDuringRollback`: panic(nil) from the rollback release callback remains pending and can be retried.
- Existing non-token partial-retain and ordinary panic rollback tests remain intact.

## Commits

- `1c3aa122` — track partial owner-token acquisitions.
- `48c7ca85` — cover token-tracked partial retain rollback.
- `56c47967` — cover nested interface owner forwarding.
- `994b3b62` — roll back clone transaction after nil panic.
- `8fee8b44` — cover rollback after retain panic(nil).
- `3bb7736f` — preserve nil-panic rollback failures.
- `04d5c4a9` — cover nil panic during rollback release.
- `2d4d2afc`, `d429d008` — normalize regression-test spacing.

## Validation

No local Go test, race, vet, or gofmt run is claimed. GitHub Actions has previously failed before runner initialization; these changes are committed but not yet validated by a successful CI execution.

## Next

Continue auditing transaction cleanup ownership when token admission closes concurrently with Host acquisition. Then verify that Environment/Context teardown receives and retries pending cleanup obligations without losing owner-token accounting.
