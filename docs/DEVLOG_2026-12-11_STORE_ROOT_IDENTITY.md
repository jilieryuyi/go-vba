# Transaction store root identity checks

Date: 2026-12-11

## Changes
- Captured the directory identity with os.Stat when opening the receipt, recovery-lease, mutation-batch manifest, and commit-evidence file stores.
- Added shared root verification using os.Stat and os.SameFile.
- Added exported VerifyRootIdentity methods on all four file-backed stores.
- Added fail-closed preflight checks to receipt journal-prefix resolution, recovery-lease acquisition and fencing-epoch reads, manifest path resolution, and commit-evidence path resolution.
- Added regression tests for directory replacement across all four stores and for a missing receipt root.

## Semantics and limitations
The identity snapshot is separate from durability capability reporting. VerifyRootIdentity performs filesystem I/O. A missing root returns ErrHostArgumentTransactionStoreRootUnavailable; a non-directory or changed directory identity returns ErrHostArgumentTransactionStoreRootReplaced.
These checks are path-based preflight diagnostics. They narrow accidental redirection but do not eliminate a hostile concurrent rename/swap race between the check and later filesystem operation. A stronger guarantee requires directory-handle-relative operations (for example openat-style APIs) with a carefully designed cross-platform implementation.

## Validation
No local Go execution was available. Formatting, compilation, unit tests, race tests, vet, and Windows behavior remain unverified. CI must be inspected before claiming a pass.

## Next
- Audit all lease methods that derive epoch/marker paths, not only Acquire.
- Decide whether to introduce a directory-handle abstraction with Unix and Windows implementations.
- Run CI and address any compile or platform failures.
