# Development handoff — WithEvents Subscribe/disposal pin regression

Date: 2026-12-09

## Implementation

Added `internal/interpreter/with_events_subscribe_disposal_integration_test.go`.

The regression deliberately calls the production `classInstance.bindWithEvents` path directly, rather than invoking a VBA member procedure. This isolates the WithEvents reservation/commit pin from the independent active-invocation guard.

Test sequence:

1. Construct a real class instance with a declared `WithEvents` field and matching event handler.
2. Start binding against a Host `EventSource` whose `SubscribeEvent` callback blocks on a channel.
3. While Host Subscribe is blocked, call `EvaluationContext.ReleaseObject`.
4. Require `ErrClassInstanceDisposalInProgress`; disposal must not consume `Class_Terminate`, close the field Environment, or invalidate the in-flight candidate.
5. Resume Subscribe and require the binding to finish successfully.
6. Retry ReleaseObject and assert exactly one subscription and exactly one unsubscribe.
7. Close the EvaluationContext.

This specifically checks that the per-field binding reservation increments the instance pin before entering adapter code, and that the pin remains held until binding publication/cleanup has completed.

## Validation status

- Test source committed in `c533ed64`, then corrected in `6ede3807` to bypass the active VBA invocation guard and isolate the WithEvents commit pin.
- No local Go toolchain execution is claimed.
- GitHub returned no push workflow run for commit `6ede3807718c8b5979899760b52f73adb6523050` at the time of inspection. This is not a test pass.
- Run focused test, `gofmt`, `go test ./...`, `go test -race ./...`, `go vet ./...`, and Windows Automation when a usable Go 1.23 runner is available.

## Additional regression coverage

Added `TestWithEventsBindingsOnSeparateFieldsProceedIndependentlyAndShareDisposalPin` in commit `5c135c44`.

The test starts the first field's Host Subscribe and holds it open, then binds a second field against an immediately returning source. It requires the second field to complete independently, while `ReleaseObject` still returns `ErrClassInstanceDisposalInProgress` because the first field retains the instance-wide pin. After the first Subscribe resumes, disposal is retried and both sources must report exactly one subscribe and one unsubscribe.

This exercises two distinct invariants together:

- Binding reservations are scoped to individual WithEvents fields; unrelated fields must not serialize behind a blocked adapter call.
- The disposal pin is scoped to the class instance; one still-running field transaction protects all field storage, even after another field has committed.

## Context.Close while Host Subscribe is active

Added `TestContextCloseDuringHostWithEventsSubscribeRetainsAndRetriesInstance` in commit `1ee6401b`.

The test blocks a real Host `SubscribeEvent`, calls `EvaluationContext.Close`, and verifies that Close reports retryable class-instance cleanup rather than marking the context closed or disposing the pinned instance. Once Subscribe resumes, the in-flight binding must reject publication because the context is closing, roll back its candidate subscription exactly once, and release its reservation. A second Close must then dispose the still-registered instance and complete the context teardown.

This covers the full context ownership handoff, not only direct `ReleaseObject`: a failed Close must retain the instance in the context registry until the active binding unwinds.

## Next implementation target

Expand the lifecycle matrix around `Context.Close`, concurrent/reentrant disposal requests, and partial unsubscribe failure across multiple fields. Verify that failed cleanup obligations remain owned and retryable, successful unsubscriptions are not repeated, and a second field's cleanup is not lost when the first field's adapter callback re-enters teardown.

Do not change production locking unless a regression demonstrates a concrete failure. Adapter Subscribe/Unsubscribe callbacks must remain outside `withEventsMu` and `eventMu`.

## Reentrant detach after an earlier field fails

Added `TestDetachWithEventsRetainsEarlierFailureAcrossLaterFieldReentrancy` in commit `9fc2dfcb`.

The test relies on deterministic field ordering: the first field's unsubscribe fails once; the later field's unsubscribe then re-enters `detachWithEvents` while the first failure is still local to the active pass and has not yet been republished to the instance registry. The outer pass must publish that failure before honoring the coalesced retry request. The retry must invoke the failed callback exactly once more, must not repeat the later field's successful callback, and must leave no retained obligations or active/retry flags.

This is a focused regression for the ownership-transfer window between adapter callbacks and failed-obligation publication. It does not require a production locking change: the existing detach pass keeps adapter calls outside the lifecycle locks and republishes failures before starting the requested retry.

Validation remains pending: the test has been added to the repository, but no Go test, race, vet, or CI success is claimed in this handoff.

## Context.Close with partial WithEvents cleanup and reentrant teardown

Added `TestEvaluationContextCloseRetriesPartialWithEventsCleanupAfterReentrantTeardown` in commits `86ebd508` and `7630f449`.

The test constructs a real class instance and installs two deterministic unsubscribe obligations:

- `alpha` fails on its first attempt and must remain registered for retry.
- `beta` succeeds, then re-enters both `EvaluationContext.Close` and `ReleaseObject` while the outer instance disposal is active. The nested calls must return their explicit reentrancy/in-progress sentinels rather than deadlock or claim success.

The first Close must retain the instance in the context registry, leave the context in its retryable closing state, preserve the original alpha failure, and run `Class_Terminate` only once. The second Close must retry alpha only, avoid replaying beta or Class_Terminate, unregister the instance, and finish context teardown.

Validation is pending; this regression has not yet been executed with Go, race detection, vet, or CI. The test is intended to establish the combined lifecycle contract before changing production synchronization.

## Cross-instance Class_Terminate release with WithEvents retry

Added `TestEvaluationContextCloseRetriesCrossInstanceWithEventsCleanupWithoutReplayingTerminate` in commit `f450cb76`.

The test creates a target instance followed by an owner instance. During context teardown, the owner's one-shot `Class_Terminate` explicitly releases the target. The target's own `Class_Terminate` runs once, but its first WithEvents unsubscribe fails. The context's already-captured teardown snapshot subsequently reaches the target and retries the retained unsubscribe obligation in the same Close pass.

Assertions cover the nested error chain, one invocation of each termination callback and the owner's cross-instance release, exactly two unsubscribe attempts (one failure plus one successful snapshot retry), complete instance unregistration, and a later Close that finishes the context without replaying any callback.

This documents the existing retry behavior rather than changing production code. Go tests, race detection, vet, and CI remain unverified for this commit.

## Architecture

GoVBA remains a standalone VBA language runtime/interpreter. Office object-model integration remains behind Host Adapters and will later connect to the user's existing Go Office kernel.

## Nested release failure recovered by the context snapshot

The cross-instance integration test was refined in commit `d1e6a8d1` to model a handled nested-release failure accurately. The owner's `Class_Terminate` records the error returned by `ReleaseObject(target)` but deliberately handles it and continues. The outer context teardown snapshot must then revisit the still-registered target and retry its failed unsubscribe callback.

The expected result is a successful first `Context.Close`: the nested release reports the original unsubscribe failure to its caller, the target's second unsubscribe attempt succeeds through the snapshot, and both termination procedures complete exactly once. This specifically checks that a failed nested disposal does not remove the target from the snapshot's later work or force a spurious context-level failure after recovery.

No production code changed. Runtime verification remains pending.

## Cross-instance field-resource release during context teardown

Added `TestEvaluationContextCloseRetriesCrossInstanceFieldCleanupAfterReleaseCallback` in commit `d3b191e0`.

The later-created owner instance has a field whose Host `Close` callback explicitly releases an earlier-created target instance. The target's own field resource fails its first Close attempt. The callback records and handles that nested release error, allowing owner teardown to finish; the context's reverse-construction snapshot then reaches the still-registered target and retries only its retained field cleanup.

The test checks the original nested error identity, exactly one owner callback and nested release, two target-resource attempts, one `Class_Terminate` per instance, complete unregister/Context.Close, and no replay after idempotent Close. This complements the WithEvents cross-instance retry case with Environment-owned object resources. Production code was not changed; runtime verification remains pending.

## Cross-instance callback-enqueued Environment cleanup handoff

Added `TestEvaluationContextCloseRetainsCrossInstanceReentrantEnvironmentCleanupHandoff` in commit `6d4ae964`.

The later-created owner instance is disposed first. Its field Host object's `Close` callback releases an earlier-created target instance. While the target's field resource is being released, that Host callback registers a new indexed-l-value cleanup snapshot into the owner's Environment through the teardown-only `retainLValueSnapshotFromCleanup` path.

The owner Environment has already detached its current l-value batch, so the newly registered obligation must remain in the live queue and keep the owner instance registered. The first Context.Close is expected to report pending class-instance cleanup; the target can already be fully disposed. A second Close drains the handed-off owner obligation and completes teardown without replaying either instance's `Class_Terminate`, the owner's trigger callback, or the target resource callback.

This is a focused regression test for cross-instance teardown plus same-Environment late queue registration. Production code was not changed. Go test, race, vet, and CI execution remain unverified.

## Dual pending obligations across a failing cross-instance callback

Added `TestEvaluationContextCloseRetainsBothCrossInstanceCleanupObligationsAfterCallbackFailure` in commit `4ea437ed`.

This extends the queue-handoff case with an independent failure on the target side. While owner A is closing, its Host field callback releases target B. B's resource callback transfers a new l-value cleanup obligation into A's already-closing Environment and then returns an error. B's resource release fails again when the context teardown snapshot reaches it, so both A and B remain registered after the first Close: A owns the newly handed-off obligation; B owns the failed resource-release obligation.

The next Close must independently drain A's transferred obligation and retry B's resource release. The target callback succeeds on its third attempt overall; the late owner cleanup runs once. Neither instance's `Class_Terminate`, A's trigger callback, nor the nested release is replayed. This checks that a failure after queue transfer does not roll back or erase the transferred obligation, and that retry state remains independently owned by both instances.

Production code was not changed. The regression source is committed, but Go tests, race detection, vet, and CI have not been executed.

## Cleanup dependency event sequence saturation

Fixed diagnostic event sequence wraparound in commit `04a22e20`. `CleanupDependencyRegistry.recordEventLocked` now stops appending diagnostic events after the last representable sequence number rather than wrapping the sequence to zero. Token registration, transfer, failure recording, and completion continue to update live ownership independently of diagnostic history.

Added `TestCleanupDependencyEventSequenceSaturatesWithoutWrapping` in commit `51ef7024`. It places the event sequence immediately before `MaxUint64`, verifies the final representable event is retained, then completes the token and verifies ownership reaches zero while event history remains stable and the registry validates.

This is a defensive diagnostic-integrity fix; it does not change cleanup ordering or token ownership semantics. Tests, race detection, vet, and CI have not been run in this environment.

## Atomic detachment of completed Environment cleanup tokens

Fixed a handoff race in commit `be0b3e65`. Previously `closeTrackedEnvironmentAs` completed the token first and only afterward acquired `Environment.cleanupTokenMu` to clear the Environment's token/registry pointers. A concurrent caller entering `ensureEnvironmentCleanupToken` could observe the completed token during that gap and treat it as a live ownership attachment, producing a spurious owner-mismatch failure.

Token completion and pointer detachment now happen together under `cleanupTokenMu`, the same lock used by token attachment. Added `TestEvaluationContextSuccessfulEnvironmentCloseDetachesCompletedToken` in commit `9c4ff338` to assert successful close leaves no stale token attachment and no pending registry obligations.

The change narrows the critical section to local registry bookkeeping; it does not invoke Host callbacks while holding `cleanupTokenMu`. Tests, race detection, vet, and CI have not been run in this environment.

## Cross-Context Environment cleanup retry ownership

Added `TestEnvironmentCleanupRetryRemainsOwnedByOriginalContext` in commit `ea4021cf`, with assertion corrections in `2da08ad6`. The test makes an Environment's first owned-object release fail under Context A, then verifies Context B cannot take over or invoke cleanup while the Environment's retry token remains attached to A's registry. A subsequent retry through A completes cleanup and detaches the token.

This confirms the existing registry-identity guard is an intentional ownership boundary, not merely a diagnostic check: the Environment's retry queue and its token must remain paired with the original context until cleanup completes. No production change was needed for this case; the earlier atomic token-detachment fix closes the successful-completion race. Tests, race detection, vet, and CI have not been run in this environment.
