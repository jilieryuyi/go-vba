# Manifest and Recovery Lease backing-directory validation

Date: 2026-12-11

## Mutation Batch Manifest

`FileHostArgumentTransactionMutationBatchManifestStore.path` now calls `os.Stat` on the configured root and requires a directory before constructing a manifest filename. This prevents a removed root from being translated into `ErrHostArgumentTransactionMutationBatchManifestNotFound`. It also prevents Save from proceeding to temp-file creation under an invalid root. No automatic recreation is attempted after store open.

Regression tests:
- `TestFileMutationBatchManifestStoreReportsRemovedBackingDirectory`
- `TestFileMutationBatchManifestStoreRejectsBackingPathReplacedByFile`

## Recovery Lease fencing epoch

`CurrentFencingEpoch` now validates the configured lease root before reading the operation epoch file. This preserves the intended distinction: an absent epoch file in a valid store means epoch zero; an absent store root is a storage failure, not an epoch value.

Regression tests:
- `TestRecoveryLeaseCurrentEpochRejectsRemovedBackingDirectory`
- `TestRecoveryLeaseCurrentEpochRejectsBackingPathReplacedByFile`

## Commits

- Manifest production: `d556ddb824dc9812798f19fd1c2dbc05823ace1e`
- Recovery Lease production: `eb54b82da35e1c9b1a9d89c4c49cf06cd0a8a271`
- Manifest tests: `21f9fcae48ffac928bf878b148e72ac9163bfb77`
- Recovery Lease tests: `068043798ded9812bf846924919d82ad80fc7ceb`
- Handoff: recorded separately in the same session.

## Validation

Pending. No gofmt, compilation, unit-test, race, vet, or cross-platform success is claimed.

## Next

Audit Recovery Lease marker publication, validation, release, stale cleanup, and gate-file handling under backing-root removal/replacement. Preserve the distinction between absent epoch data inside a valid directory and an unavailable store.