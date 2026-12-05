# 2026-12-05 — Public Host write/rollback error surface

## Changes

- Exported `HostArgumentWriteError` and `HostArgumentRollbackError` from the root `govba` package as aliases of the interpreter's structured error types. Host adapter consumers can now use `errors.As` without importing an internal package.
- Added `TestPublicSessionReportsVersionedArrayCompensationConflict`. The forward array CAS succeeds, a later scalar Host write fails, and the compensating array CAS conflicts. The test asserts the primary failing argument index, rollback failing argument index, `errors.Is` visibility of the compensation conflict, `errors.As` access to the structured error, and `StorageMayBeInconsistent() == true`.
- Corrected stale Host adapter documentation that still described Array ByRef as unavailable. Documented the difference between best-effort multi-location compensation and a true cross-location atomic transaction.

## Verification

- Test changes committed; no local source checkout is available because the container cannot resolve GitHub DNS. Go 1.23.2 is installed, but no gofmt/compile/test/race/vet command has been run against this commit.
- Actions result must be inspected separately; a job with `runner_id=0` and no steps has not executed tests.

## Next

1. Test multiple versioned arrays with partial commit and reverse-order compensation.
2. Test multiple rollback failures and stable error ordering.
3. Consider an explicit host transaction interface for adapters that can provide genuine atomic multi-location commit, keeping the current CAS/compensation path as fallback.
