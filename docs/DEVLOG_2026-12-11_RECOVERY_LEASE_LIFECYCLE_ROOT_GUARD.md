# Recovery Lease lifecycle root guard

Date: 2026-12-11

## Change

Introduced `validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot` and applied it consistently before lifecycle operations enter the per-operation recovery gate:

- `Acquire`
- `CurrentFencingEpoch`
- `ValidateActiveRecoveryLease`
- `RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease`
- lease `Release`

The guard requires the configured root to exist and remain a directory. It preserves the distinction between an absent epoch/lease record inside a valid store and an unavailable backing store. In particular, active-lease validation no longer classifies a missing store as merely a stale epoch, and Release leaves the lease object retryable when the root is unavailable.

## Tests

`TestRecoveryLeaseLifecycleRejectsUnavailableBackingRoot` covers:

- Acquire after root removal: no lease and no directory recreation.
- Active lease validation after root removal: explicit `os.ErrNotExist`, not stale-epoch classification.
- Release after root replacement by a regular file: must fail and preserve replacement sentinel.
- Verified stale cleanup after root replacement: must fail and preserve replacement sentinel.

## Commits

- Production: `2dc539aad474c6a7959df72724ff4ccaee518045`
- Tests: `c87f5e60ee3bbd7a711921d19e8a32f29662ff1f`
- Handoff: recorded separately.

## Validation

Pending. No local or CI test success is claimed.

## Important limitation

The root check is a fail-fast guard. It does not eliminate a hostile concurrent path-swap race between `os.Stat` and later pathname operations. The next hardening step is to inspect gate-file identity, symlink/hard-link behavior, and whether the platform locking primitive remains attached to the same inode when the root is replaced. Do not claim descriptor-relative race freedom without implementing and testing it.