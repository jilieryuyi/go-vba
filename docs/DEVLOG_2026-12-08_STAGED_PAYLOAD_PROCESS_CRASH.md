# Stored-payload recovery after an actual process crash

Date: 2026-12-08

## Scope

Extend the previous coordinator crash regression to exercise the real durable staging path, not merely the operation registry.

## Implementation

Added `TestStoredPayloadCrashHelper` and `TestStoredPayloadRecoveryAfterActualProcessCrash` in `host_argument_transaction_staging_recovery_reopen_test.go`.

The child process:
1. Opens a file-backed WAL operation registry and file-backed staging store.
2. Calls `ExecuteWithStagingStore`, whose stage callback returns an opaque Host adapter mutation payload.
3. The staging store durably saves the payload before the coordinator records `CommitDecided`.
4. The publisher callback exits the process immediately, before returning a Host result token.

The parent process:
1. Confirms the child exited at the intended crash boundary.
2. Reopens the WAL and staging store independently.
3. Verifies the registry retained `CommitDecided` and the exact staged payload bytes survived.
4. Calls `RecoverStoredCommitDecision` and verifies the recovery publisher receives the original request identity and exact payload.
5. Verifies the operation transitions to `Committed` and a second recovery pass does not invoke the publisher again.

## Safety boundary

This is stronger than a same-process reopen test: it demonstrates persistence of the staged payload and commit decision across abrupt child-process termination, and exercises the fresh-process recovery API.

It still does not establish exactly-once external effects. The Host adapter's recovery publisher must use the stable operation identity as an idempotency key against the Host's authoritative transaction mechanism. The WAL registry explicitly does not provide cross-process writer locking or atomic coupling to external Host writes; this test uses sequential ownership across a crash boundary, not concurrent multi-process mutation.

## Validation

Code was committed through the GitHub repository API. No local Go toolchain was run. gofmt, focused/full tests, race, vet, and Windows execution remain unverified until CI reports an actual run.

## Next

Add an abrupt-crash test after Prepared reservation but before the durable staged payload and commit decision. Then define an explicit stale-Prepared recovery policy that never re-runs VBA unless the Host can prove no side effect was staged or published.
