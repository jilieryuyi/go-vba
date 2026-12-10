# Receipt backing path replacement after open

Date: 2026-12-11

## Change

Added a regression test for a backing directory that is replaced by a regular file after the receipt store has been opened. The test verifies both Load and Save reject the changed storage path instead of reporting a missing receipt. It also checks that the store does not recreate or overwrite the replacement file.

This complements the preceding directory-removal regression and protects the distinction between an absent journal entry and an unavailable or structurally invalid journal directory.

## Test

TestFileMutationReceiptStoreRejectsBackingPathReplacedByFile

## Commit

32c100bf4bed953355a2342f29e4d8a58d687a62

## Validation

Pending. The previous Actions job-log retrieval returned BlobNotFound; no test result is claimed for this change.

## Next

Audit recovery lease, immutable manifest, and commit-evidence scanners for the same empty-glob ambiguity, then add matching backing-path replacement tests.