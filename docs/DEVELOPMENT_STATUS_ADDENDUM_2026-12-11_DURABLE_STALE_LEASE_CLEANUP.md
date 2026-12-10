# Development status addendum — 2026-12-11 durable stale lease cleanup retry

## Change

Hardened `RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease` for the unlink/directory-sync failure window.

Previously, if the marker had already been removed but syncing the parent directory failed, a retry returned `os.ErrNotExist` without retrying the directory sync. The operation could therefore not establish durable completion through its retry path.

Now, when the marker is already absent, cleanup re-syncs the parent directory and returns success only after that sync succeeds. This makes the retry path idempotent while preserving the durability boundary: an absent marker alone is not treated as proof that its removal is durable.

Added a second invocation to `TestRemoveVerifiedStaleRecoveryLeaseAcceptsStrictlyValidMarker` to cover successful idempotent retry after the marker is absent.

## Commits

- `b6e919a8c42dfef741edc2b9bb7ed1559239d02d` — retry directory synchronization when stale marker is already absent.
- `bb5cd0f38fe20b7ee35935f57ce43abcf4a54546` — cover idempotent cleanup retry.

## Validation

Changes committed to `main`. CI runner allocation has previously failed before any job steps. No test or build pass is claimed until a runner actually executes the workflow.

## Next

Add deterministic fault injection around directory synchronization so tests can reproduce: unlink succeeds, directory sync fails, retry sync succeeds. Then apply the same fault model to normal lease release and verify the lease object's in-memory released state remains retryable until durability is confirmed.
