# 2026-12-07 — reentrant cleanup while concurrent retries run

## Scenario covered

Added `TestAutomationOwnedReferenceCommitMergesReentrantCleanupAcrossConcurrentRetries`.

The test combines three behaviors in one controlled interleaving:

1. Commit publishes the staged cell value and starts releasing the superseded cell owner.
2. That owner's Release callback re-enters `Stage` after the transaction is terminal. The rejected candidate's first cleanup attempt blocks and then fails, creating a new pending obligation.
3. A concurrent `RetryCleanup` runs while the rejected candidate's first Release is in flight; after the callback returns and the obligation is queued, another retry drains it while the original Commit callback remains blocked.

The outer Release then fails. The test verifies Commit retains that separate obligation, a final retry releases it, the pending queue drains, and the committed VT_I4 value/version remain unchanged.

This checks both sides of the detach-before-callback boundary: an in-flight owner is not concurrently released, and an obligation added by a reentrant callback is not overwritten by a later cleanup pass.

## Commit

- Regression test: `94970d9d284ffb877d18d87d0f1b29575825f8b8`

## Verification

No Go test process was executed in this environment. Do not interpret a GitHub Actions run that fails before runner allocation as a code/test failure or as a passing test.

## Next

Audit concurrent `RetryCleanup` passes that each detach different pending batches and then fail independently. Their restoration order must preserve reverse-acquisition semantics even when callbacks add more obligations between detach and restore. Add a deterministic interleaving test before changing synchronization.
