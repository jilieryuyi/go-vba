# Automation transaction cleanup serialization

Date: 2026-12-07

## Change

Serialized transaction-owned Automation cleanup callbacks with a dedicated cleanup mutex.

- Commit / Rollback cleanup and RetryCleanup now share one cleanup lane.
- closeOwners uses TryLock. If another cleanup callback is active, later owners are registered in the transaction pending queue in stable acquisition order rather than being released concurrently.
- RetryCleanup also uses TryLock; a re-entrant retry from inside an external Release callback returns without blocking. The active pass does not overwrite queued work, so a later explicit retry can drain it.
- This avoids concurrent COM Release execution across cleanup batches while preserving the rule that transaction locks are not held across external callbacks.

## Regression coverage

Added TestAutomationOwnedReferenceTransactionRetryDoesNotOverlapCommitRelease.

The test blocks a Commit-time Release callback, re-enters RetryCleanup, and verifies a separately queued owner is not released concurrently or lost. After Commit completes, a subsequent retry releases that owner exactly once.

## Verification

The implementation and regression test were committed to main:

- Runtime: 78c0368d1cc317788d8a5bd0f3e863b58def88a9
- Regression test: e7f2eada1dc5837d530f88515a62a55887cb26dd
- Test fixture assertion correction: 4b247cf25f676e1cfa492a6bb535cdc00274ac4f

No matching push workflow run was returned for the test commit. No local Go toolchain checkout is available in this session. Therefore gofmt, focused tests, go test ./..., go test -race ./..., and go vet ./... remain unverified. Do not treat the commits as a passing test result.

## Next

1. Run the focused transaction cleanup regression and race test on an assigned Go runner.
2. Extend the same serialization contract to the Begin partial-construction failure path and verify multi-cell conflict cleanup ordering.
3. Audit whether the cleanup lane needs an explicit result indicating that work was queued for a later retry, rather than returning nil on a non-blocking re-entrant retry.
