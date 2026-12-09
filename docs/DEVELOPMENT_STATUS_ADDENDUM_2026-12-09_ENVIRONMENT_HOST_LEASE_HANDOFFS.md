# Development addendum — Environment cleanup Host lease handoffs

Date: 2026-12-09

## Change

Added `internal/interpreter/context_close_environment_handoff_test.go` with two three-pass teardown regressions:

1. A module Static Environment resource registers a Host lease cleanup callback while the Static Environment is being closed.
2. A module-variable Environment resource registers a Host lease cleanup callback while the module Environment is being closed.

In both cases the handed-off lease deliberately fails on its first retry and succeeds on the following pass.

## Required invariants covered

- A callback registered into an already-drained earlier cleanup phase is not executed recursively in the same Close pass.
- The context remains sealed and retryable after the back-edge is discovered.
- Static cleanup may complete and detach its registry entry, but its module parent and root remain alive while the handed-off Host lease is outstanding.
- Module-variable cleanup may complete and detach the module Environment, but the shared project root remains alive while the handed-off Host lease is outstanding.
- A failed Host lease retry is retained without replaying the original Environment object's Close callback.
- A later Close drains the lease and converges to a fully closed context.

## Validation status

- Test source committed to `main`.
- The test file was fetched back from GitHub and its final contents inspected.
- No Go compiler or test runner was invoked in this session. These regressions are pending CI execution; no passing result is claimed.

Required CI commands:

```sh
gofmt -w internal/interpreter/context_close_environment_handoff_test.go
go test ./internal/interpreter -run 'TestEvaluationContextClose(StaticEnvironmentHandoff|ModuleVariableHandoff)'
go test ./...
go test -race ./...
go vet ./...
```

## Follow-up

Continue the callback-edge inventory from `SESSION_HANDOFF_2026-12-09_CLEANUP_DEPENDENCY_TOKENS.md`. The next useful target is a callback that registers an earlier-phase obligation and itself returns an error or panics, verifying that both the original retry and the newly handed-off obligation retain independent ownership without duplicate execution.


## Follow-up — failed and panicking source callback

A second regression batch extends the handoff scenario to callbacks that do not return success:

- The Environment-owned object registers a Host lease, then returns an injected error.
- The same sequence is tested with a panic instead of an error.
- The handed-off Host lease independently fails on its first retry.
- The Environment object's original Close callback must not be replayed while the earlier Host lease phase is still blocked.
- After the Host lease retry succeeds, Environment cleanup retries the original object callback and completes.

The expected convergence is three Close passes with independent attempt counts: Environment callback 1/2 and Host lease 0/1/2. This proves that the handoff does not erase the source callback's failure state, and that panic recovery does not discard the newly registered obligation.

Test added in `internal/interpreter/context_close_environment_handoff_test.go`:
`TestEvaluationContextCloseRetainsEnvironmentFailureAndHostLeaseIndependently`.

This remains pending execution by Go CI; source inspection is not a substitute for compilation or test execution.


## Follow-up — concurrent dependency registration

Added `TestCleanupDependencyRegistryConcurrentRegistrationPreservesUniqueIDsAndOwnerCounts` to `internal/interpreter/cleanup_dependency_test.go`.

The test launches 256 concurrent registrations across four owners and checks:

- Every successful registration receives a non-zero, unique token ID.
- The registry total and per-owner counts match the completed registration set.
- Concurrent completion of all returned tokens drains both the total ledger and owner index.

This complements the existing concurrent completion and transfer tests by exercising the registry's creation path under contention. The test is committed but has not been run locally; CI execution is still required.


## Follow-up — stable token diagnostics

Implemented `CleanupDependencyInfo` and `CleanupDependencyRegistry.PendingTokens()`.

The new API returns a detached snapshot sorted by stable token ID, including each outstanding token's current owner. This makes it possible to distinguish a true ownership transfer from accidental completion plus re-registration, even when aggregate owner counts happen to remain unchanged.

Added `TestCleanupDependencyPendingTokensPreservesIdentityAcrossTransfer`, which verifies:

- The same token ID survives an Environment-to-retry-owner transfer.
- The owner changes while the outstanding obligation count remains constant.
- Snapshot mutation cannot modify the registry.
- Completed tokens disappear from subsequent snapshots.

This is a diagnostic foundation only; teardown scheduling remains governed by the existing conservative phase barriers.


## Follow-up — bind Host Lease queue entries to their tokens

The Host Lease queue has been migrated from a bare callback slice to `[]trackedCleanupObligation`. Each entry now carries both:

- The retry callback.
- The exact `CleanupDependencyToken` registered for that callback.

The drain completes the attached token only after that entry's callback succeeds. On failure, the complete entry (callback plus same token pointer) remains in the retry queue. Newly registered entries remain separate from the detached active batch and retain their existing FIFO retry ordering.

The generic callback wrapper remains in place for Enumerator and Transaction queues; those owner families are not yet migrated. This is an incremental migration, not a claim that every cleanup queue is now token-bound.

Extended `TestEvaluationContextCloseTracksHostLeaseTokenUntilSuccessfulRetry` to assert that the token ID and owner are unchanged after a failed release and before the successful retry.


## CI status for Host Lease queue migration

GitHub Actions created run `48259513961` for commit `87c872e`, but both jobs concluded `failure` almost immediately and report no executed steps and runner ID `0`. The available job metadata therefore does not establish a Go compile or test failure, nor does it establish a passing build. Treat this change as unverified until a runner executes the workflow and provides actionable logs.


## Follow-up — bind rejected Transaction queue entries to their tokens

The rejected Host argument Transaction queue has now also migrated to `[]trackedCleanupObligation`, matching the Host Lease representation.

- Registration stores the cleanup callback and its token in one queue entry.
- The detached-batch drain completes the token only after the callback returns successfully.
- Failed callbacks retain the original entry and token for retry.
- Reentrant enqueue during a drain creates a distinct entry; failed older entries retain their existing ordering ahead of newly enqueued work.

Updated the direct queue-seeding tests to construct tracked entries explicitly, including nested/reentrant registration and late-phase enqueue cases. Extended the transaction retry test to verify the original token ID and owner survive a failed attempt while a second token is registered for reentrant work.

Enumerator remains on the callback-wrapper representation and is the next candidate for migration. This change does not alter the established cleanup phase ordering.


## CI status for Transaction queue migration

GitHub Actions run `48260135721` for commit `52cfd1d` also terminated both Go 1.23 jobs before any steps executed. Both jobs show runner ID `0`, empty step lists, and `failure` conclusions. This is an infrastructure/runner startup failure in the available metadata, not a reported compiler or test assertion. The code remains unverified by CI; no local Go toolchain was available in this workflow.


## Follow-up — bind Enumerator queue entries to their tokens

The Host `For Each` Enumerator cleanup queue has now migrated from bare callbacks to `[]trackedCleanupObligation`, completing the same identity model already used by Host Lease and rejected Transaction cleanup.

- Enumerator registration stores its callback and token in one queue entry.
- The detached Enumerator drain completes the token only after a successful callback.
- Failed callbacks retain the original entry and token for the next `Close` attempt.
- Reentrant registrations remain in the live queue and are not folded into the detached batch.
- The established order remains unchanged: Enumerator cleanup still runs in its existing phase relative to Host Lease and Transaction cleanup.

Updated direct queue-seeding tests and late-phase enqueue fixtures to construct tracked entries. The combined Host Lease / Enumerator retry test now asserts that the Enumerator token ID survives a failed close and that the Enumerator owner has no pending token after successful retry.

The three callback queues Host Lease, Enumerator, and Transaction now share one queue-entry representation. Clone Rollback, Environment, Variant, LValue, and Frame retain their specialized representations pending a separate audit.


## CI status for Enumerator queue migration

GitHub Actions run `48260719137` for commit `1ba74d8` ended with both Go 1.23 jobs failing before any workflow steps ran. Both jobs report runner ID `0` and empty step lists. This again provides no compiler or test diagnostics; the Enumerator migration remains unverified by an executing CI runner.


## Follow-up — bind Clone Rollback queue entries to their tokens

The interpreter-level Clone Rollback queue now stores `trackedCloneCleanup` entries, pairing each `PendingObjectReferenceCleanup` retry handle with its original `CleanupDependencyToken`.

- The queue no longer relies on a parallel handle-to-token map to recover token identity during draining.
- A separate retained-handle set remains intentionally in place as a deduplication/in-flight marker. It prevents the same handle from being queued twice, including when a cleanup callback re-enters while the current batch is detached.
- A failed `Retry` preserves the original queue entry and token.
- A successful `Retry` completes the attached token and removes the retained-handle marker.
- If token registration is exhausted, the retry handle is still retained and deduplicated with a nil token, preserving the previous fail-safe cleanup behavior.

Lifecycle tests now exercise duplicate handoff suppression, stable token ID/owner across a failed Close, and token plus marker completion after successful retry. Direct context test fixtures now use the retention helper or an explicit empty tracked entry.

The Environment cleanup path still uses its own environment-to-token map because it supports synchronous close attempts and retry-owner transfers; that lifecycle needs a separate design pass rather than a mechanical queue conversion.


The Clone Rollback queue migration and its fixture cleanup were committed through `88bde48`. No workflow run was returned for that final fixture-only commit at the time of the repository readback. No local Go toolchain execution was performed in this session, so compilation and test results remain unverified.


## Follow-up — make Environment cleanup token travel with its retry target

The interpreter no longer keeps a parallel `map[*Environment]*CleanupDependencyToken` on `EvaluationContext`. The retry token is now attached directly to the `Environment` it describes.

- The first context-managed close registers one token and stores it on the Environment.
- A failed close transfers that same token from its phase owner to `context:environment-retry`.
- A later Close attempt reuses the attached token rather than allocating a new obligation.
- A successful close completes the token and clears the Environment field.
- Procedure-frame cleanup uses the same mechanism with its own initial owner.
- The Environment's separate `cleanupDependencies` registry remains responsible for Environment-owned l-value snapshots; it is not conflated with the context-level close token.

This removes the context-side parallel lookup map while preserving the exact Environment identity and retry-owner transition. Regression tests assert that the token is attached under the retry owner after failure and detached after successful retry.


The Environment token attachment also records its originating registry and is guarded by an Environment-local mutex. A different EvaluationContext cannot silently reuse a token that is counted by another registry; it receives `ErrCleanupDependencyOwnerMismatch`. The original context can still retry the same Environment and complete the same token. A regression test covers this cross-context rejection and successful owner-context retry.


## Follow-up — close Variant and Procedure Frame handoff gaps

The Procedure Frame and Variant queues now bind cleanup identity at the ownership-transfer boundary:

- Procedure invocation unwind calls `retainPendingFrameCleanup`, which attaches the frame's context token and originating registry before the frame enters the retry queue. The Environment continues to carry that token through the failed-Close transfer to `context:environment-retry`.
- Variant results made unusable by a failed activation close now enter the queue through `trackVariantCleanup`; they no longer bypass token registration on that production path.
- Regression coverage verifies Variant token counts across reentrant enqueue and successful retry, and verifies that failed Procedure Frame closes preserve their attached token until retry completes.
- Persistent indexed LValue snapshots remain owned by their Environment and already pair each snapshot with its acquisition-time `environment:lvalue-snapshot` token. Their release queue is not duplicated in the Context.
