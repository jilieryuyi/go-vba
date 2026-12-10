# WAL path identity verification

Date: 2026-12-11

## Changes
- Added an explicit filesystem-backed WAL path identity check.
- The check serializes with WAL operations using the shared path mutex and instance mutex.
- It compares the open file descriptor with the current path using os.SameFile.
- A missing or replaced path fails closed; the method does not recreate, reopen, or repair the journal.
- Added tests for a removed path and, on non-Windows systems, a replaced path.

## Scope
State remains a no-I/O lifecycle snapshot. VerifyPathIdentity is separate because it performs filesystem I/O. Append and Entries already perform path identity checks before replay or append.

## Validation
No local Go execution was available. Formatting, compilation, unit tests, race tests, vet, and Windows behavior remain unverified. The replacement test is skipped on Windows because open-file rename semantics differ.

## Next
Run pull-request CI, then extend root-directory identity checks to receipt, recovery-lease, manifest, and commit-evidence stores.
