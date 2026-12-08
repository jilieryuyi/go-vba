# Concurrent immutable batch manifest publication regressions

Date: 2026-12-08

## Changes

Added two concurrency tests for the file-backed immutable mutation batch manifest store. Both tests use independently opened store instances sharing one directory, exercising the actual create-only publication path rather than a shared in-memory mutex.

- Identical concurrent publication: 24 writers publish the same request-bound manifest. Every writer must succeed idempotently, and the persisted manifest must equal the candidate.
- Conflicting concurrent publication: two writers publish different mutation digests for the same operation identity. Exactly one must win; the other must receive `ErrHostArgumentTransactionMutationBatchManifestConflict`. The persisted manifest must match exactly one submitted candidate.

Commit: `38d0c37400829a079c978be569a7da6feb34a2b7`.

## Validation status

The tests have been committed but not executed. This workflow had no available Go execution runner; gofmt, focused tests, full suite, race detector, vet, and Windows filesystem behavior remain unverified.

## Next

Add subprocess crash/restart coverage at Applying/Applied boundaries, then exercise recovery against the Host adapter without re-running VBA source execution.
