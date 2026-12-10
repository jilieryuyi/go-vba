# Development status addendum — 2026-12-10 Clone Rollback Release panic recovery

## Change

- Added `TestPublicHostTransactionAdapterRetriesCloneRollbackAfterReleasePanic` in `host_argument_stage_array_ownership_test.go`.
- The fixture makes the second nested Retain fail and makes the first rollback Release panic, yielding a retryable `PendingObjectReferenceCleanup`.
- The first adapter `Close` must recover the panic from `PendingObjectReferenceCleanup.Retry`, keep the same cleanup handle queued, and avoid invoking the underlying Host `Close`.
- The second `Close` must retry that handle to completion before closing Host exactly once. A third `Close` remains idempotent.
- Extended the local partial-clone test owner with a panic injection counter; existing error-based rollback tests retain their previous behavior.

## Commits

- Regression test: `098bde9bcad0ccc26fc20d8c4fc36818e47db2ca`.
- Formatting follow-up: `176522085f1673c976d37deabd798b97250fe760`.

## Validation

- GitHub Actions run `48489251880` for the formatting follow-up completed with conclusion `failure`.
- No local test execution is claimed. Earlier CI runs have repeatedly returned failed Go 1.23 jobs without actionable step output; inspect the workflow runner/log path before treating this regression as verified.
- No race, vet, Windows Automation, or full-suite pass is claimed.

## Next

- Add cross-queue reentrancy coverage where a clone rollback retry registers a Stage cleanup and a Stage release registers a clone rollback handle.
- Verify cleanup queue ordering and no Host Close while either queue receives new obligations during the same Close pass.
- Restore actionable CI diagnostics and run focused package tests before broad compatibility work.
