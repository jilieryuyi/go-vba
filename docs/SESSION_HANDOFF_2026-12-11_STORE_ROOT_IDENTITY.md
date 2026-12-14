# Session handoff — transaction store root identity

Date: 2026-12-11

## Current focus
Continue hardening durable Host argument transaction storage while preserving the runtime-first GoVBA scope. Do not duplicate the user's existing Go Office kernel.

## Latest changes
- WAL has explicit VerifyPathIdentity() checking the open file descriptor against the configured path.
- Receipt, recovery-lease, mutation-batch manifest, and commit-evidence stores now capture root os.FileInfo at open time.
- All four stores expose VerifyRootIdentity().
- Root identity checks use os.Stat and os.SameFile. Missing root returns ErrHostArgumentTransactionStoreRootUnavailable; changed or non-directory root returns ErrHostArgumentTransactionStoreRootReplaced.
- Primary entry points preflight root identity: receipt journalPrefix, recovery lease Acquire and CurrentFencingEpoch, manifest path, and commit-evidence path.
- Regression tests cover replacement of each store root and a missing receipt root.

## Security boundary
This is a path-based preflight check. It narrows accidental redirection but does not eliminate TOCTOU races against a concurrent directory rename/swap. Do not describe it as a directory-handle sandbox or as complete hostile-filesystem protection. A stronger design would use directory-handle-relative operations with Unix/Windows-specific implementations.

## Validation
No local Go execution was available. Formatting, compilation, unit tests, race tests, vet, and platform matrix remain unverified. Inspect CI before claiming success.

## Next
1. Audit all lease operations deriving marker/epoch paths to ensure consistent root checks.
2. Inspect current CI workflow and run results.
3. Consider a directory-handle abstraction if the security model requires resistance to concurrent path replacement.
4. Keep capability snapshots no-I/O and separate from filesystem-backed health checks.
