# Development status addendum — 2026-12-10 Stage Release panic recovery

## Change

- Added `TestPublicHostTransactionAdapterRetriesStageCleanupAfterReleasePanic` in `host_argument_stage_array_ownership_test.go`.
- The fixture injects a panic from a callback-snapshot native Release on the first cleanup attempt, then succeeds on retry.
- The first adapter `Close` must recover the panic, preserve the exact pending snapshot, and avoid closing the underlying Host transaction.
- The second `Close` must retry the retained snapshot, release it exactly once, and close the Host transaction exactly once. A third `Close` remains idempotent.

## Commits

- Regression test: `b42f366744cab4a9217f6e29349770933008a8e5`.
- Formatting follow-up: `f1c9ef5f02d00144cb39f0d7d7aadcfce5bad043`.

## Validation

- GitHub Actions run `48488779183` for the formatting follow-up completed with conclusion `failure`.
- The earlier runs in this work session also failed in the Go 1.23 jobs and exposed no actionable step output (`steps: null`).
- This change is not claimed as locally tested or CI-verified. The runner/logging failure remains an open validation blocker.

## Next

- Add the corresponding panic/retry regression for pending clone rollback handles, not only stage snapshots.
- Inspect whether a recovered panic leaves every lease handle retryable and whether repeated panic attempts preserve queue ordering.
- Restore actionable CI logs before declaring the lifecycle work complete.
