# Host mutation failure-window regressions (2026-12-10)

## Changes

Two recovery-boundary regressions were added.

### 1. Lease revoked after observation, before apply

`TestAtomicMutationAdapterRejectsLeaseRevokedAfterObserveBeforeApply` uses the file-backed recovery lease store and the real atomic adapter contract model. The test adapter releases the acquired lease immediately after the pre-apply Host observation. The Host store independently validates the token against the active lease marker inside its serialized atomic transaction.

Expected behavior:
- the Host transaction rejects the revoked token;
- no Host side effect is applied;
- the durable receipt remains Applying for a later owner;
- the coordinator surfaces the stale/revoked lease error.

This verifies that coordinator preflight ownership checks are not treated as sufficient authority for the side effect.

### 2. Host commit succeeds, receipt publication fails, process reopens

`TestMutationExecutorRecoversHostCommitAfterReceiptPublicationFailureAndReopen` injects a one-time failure when publishing the terminal Applied receipt after the Host adapter has moved authoritative state to ExpectedAfter.

The test then opens a fresh file receipt store instance against the same journal directory and retries reconciliation. Recovery observes ExpectedAfter and publishes Applied without invoking Host Apply again.

The test asserts one Host Apply across the failed receipt publication and reopened journal.

## Boundaries

These tests exercise deterministic in-process fault injection and file-journal reopen. The Host adapter instance models durable Host-owned state across the GoVBA receipt-store reopen; it is not a real process kill, external database, or Office document host. Production Host implementations still must atomically validate the current lease token/epoch, deduplicate the idempotency key, compare state, and commit the side effect in their own durable transaction.

## Commits

- `c6da31a` — receipt publication failure and reopen recovery.
- `ab71e82` — lease revocation between Observe and Apply.

## Validation

No test or race-detector pass is claimed until a Go runner executes the suite. The latest GitHub Actions lookup must be checked for actual jobs and logs.

## Next

Add a real restart/reopen test around the Host-owned idempotency ledger abstraction, and strengthen receipt terminal-state recovery so a visible-but-not-directory-synced Applied entry is explicitly re-synced after reopen.
