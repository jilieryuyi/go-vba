# Commit Evidence backing path replacement after open

Date: 2026-12-11

## Change

Added a regression test for the immutable Commit Evidence store when its configured backing directory is removed and replaced with a regular file after Open. Both Load and Save must surface the filesystem failure; Load must not translate it into CommitEvidenceNotFound. The test additionally asserts that the replacement file remains untouched.

## Test

`TestFileCommitEvidenceStoreRejectsBackingPathReplacedByFile`

## Commit

`3355cf52308398d667098074e17b22010ddeb279`

## Validation

Pending. No formatting, compilation, test, race, vet, or platform success is claimed.

## Next

Add the equivalent Recovery Lease regression and inspect Manifest storage implementation before extending the same invariant.