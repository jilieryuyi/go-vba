# Commit Evidence missing-directory classification

Date: 2026-12-11

## Problem

The immutable Commit Evidence store previously called os.ReadFile directly after deriving the evidence path. When the backing directory had been removed after Open, ENOENT could be translated into ErrHostArgumentTransactionCommitEvidenceNotFound. That incorrectly represented an unavailable store as an absent evidence record.

## Fix

FileHostArgumentTransactionCommitEvidenceStore.path now stats the configured root and rejects a missing path or a path that is no longer a directory before returning the record path. It does not recreate the directory.

## Regression coverage

- TestFileCommitEvidenceStoreReportsRemovedBackingDirectory
- TestFileCommitEvidenceStoreRejectsBackingPathReplacedByFile

## Commits

- Production: `f4d58252e23dc22e06cf06253b64fe6061350aff`
- Tests: `8bc0983b8cb13fabeeab1cb7174c86801286907f`

## Validation

Pending. No formatting, compilation, unit-test, race, vet, or platform success is claimed.

## Next

Audit Recovery Lease and Mutation Manifest stores for equivalent missing-directory classification and path replacement behavior.