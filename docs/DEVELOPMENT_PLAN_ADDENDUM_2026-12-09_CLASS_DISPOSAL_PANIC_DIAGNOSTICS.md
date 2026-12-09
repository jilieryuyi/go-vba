# Development addendum — class disposal panic diagnostics

Date: 2026-12-09

## Change

Expanded direct `EvaluationContext.ReleaseObject` regression coverage for cleanup panics:

- An error-valued panic payload remains discoverable through `errors.Is` after the disposal boundary converts the panic to `InterpreterCallbackPanicError`.
- A panic payload whose `Error()` method panics cannot make formatting the returned disposal error panic again; the diagnostic falls back to a stable formatter-failure message.
- Both failed cleanup paths leave the class instance registered and retryable. A later successful cleanup completes disposal.

The tests exercise explicit disposal rather than relying on the outer `EvaluationContext.Close` recovery path.

## Validation

- Commits: `1e5fddf744ed9c8935c76fa9015bd582092ba62c`, `81042b75d6b47e5e03fd8381cd8c2b5fbef40338`.
- The workflow for the first test commit failed before runner allocation (`runner_id=0`, no steps).
- The workflow for the second commit was queued when this note was written. No test, race, vet, or Windows Automation pass is claimed until job steps actually execute.

## Next

Continue with disposal retry tests across multiple owned resources, including mixed successful cleanup, error return, and panic in a single teardown pass. Preserve the one-shot `Class_Terminate` rule and keep retryable resource ownership attached until each release succeeds.


## Follow-up: per-environment panic containment

A later disposal pass exposed a broader reliability boundary: a panic escaping one owned Environment's Close could abort traversal before sibling environments were attempted. Added closeClassEnvironment around each owned Static and field Environment. A failed environment remains attached for retry; successful siblings are detached and are not released again. The aggregate keeps both ordinary cleanup causes and contained callback panic diagnostics.

Regression coverage combines:
- an ordinary release error in one Static Environment;
- a successful sibling Static Environment;
- a panic from a field-owned object release;
- a retry that revisits only the two failed environments and unregisters the instance.

Implementation/test commits: ca8144433632cd84d91eb830064c6684ee840951, ca38915ebab5bce63e0c036568e4865d5e3f32c3, e63cbfdc50e00aeefadc6c318fd8f8fefd87f483.

Validation remains pending: the GitHub Actions jobs have repeatedly terminated with runner_id=0 and no steps, so no Go test, race, vet, or Windows Automation result is claimed.


## Follow-up: mixed independent Environment failures

The mixed-failure regression fixture now defines its own shared-state Automation object instead of depending on an unavailable fixture type. It exercises independent owned field and Static Environments in one class instance: one Static release returns an ordinary error, a sibling Static release succeeds, and field release panics. The assertions verify both error causes and Environment-specific diagnostic context, retention of failed Environments, no second release of successful siblings, and successful instance unregister after retry.

Regression test commit: f2581e282cac13e783f63f8765a19454efbc6317.

The current CI run still reports runner_id=0 with no steps for both Linux and Windows jobs. Compilation and test execution therefore remain unverified; do not interpret the Actions failure as a code-level test failure or as a passing test result.


## Follow-up: per-cell temporary argument cleanup panic isolation

A second detached-queue hazard was found in `retryTemporaryArgumentCleanup`: a panic from `runtime.CloseOwnedObjectReferences` or `cell.retryObjectCleanup` could escape the loop after the pending-argument batch had been detached, skipping sibling cells and bypassing the queue's normal failed-entry merge. Added `retryTemporaryArgumentCellSafely` to contain callback panics per cell and preserve the callback panic as `InterpreterCallbackPanicError`. Both immediate temporary-argument cleanup and deferred queue retries now use the same per-cell boundary. Failed cells are retained; successful siblings are not replayed; reentrant queue additions remain intact.

Regression coverage: `TestTemporaryArgumentCleanupRetryContainsPerCellPanic` injects a one-shot Release panic, verifies the sibling is still released in the first pass, confirms only the failed cell remains queued, and verifies the second pass completes without repeating the sibling release.

Implementation commits: e804cd97252ff749ebcedc3499f299b4e798d615, c9d8e9840e140a120a7475f7898c1e633fa7eaf0. Test commit: 0eee9c2fcb872358a46474fb7dc25eddad492f9c.

CI remains unavailable at runner initialization: the latest workflow run has runner_id=0 and no executed steps. No compile or test pass is claimed.


## Follow-up: deterministic WithEvents teardown order

`detachWithEvents` previously traversed the per-field unsubscribe map directly. Although each field preserved its own callback registration order, map iteration made cross-field adapter teardown order nondeterministic. The detach pass now snapshots and sorts field keys before invoking callbacks. This makes host-visible teardown ordering and joined diagnostic ordering reproducible while preserving callback order within each field and the existing failed-callback retry behavior.

Regression coverage: `TestDetachWithEventsUsesDeterministicFieldOrder` verifies lexicographic field order and registration order within a field.

Implementation commit: 67251221dddc76030b5dc676e6d0b2b40b99e157. Test commit: 24db6239a04bd2bae9eb194223d36be050f24bc9.

CI remains unverified: the latest Actions runs have failed or queued without a runner being assigned; no Go test pass is claimed.


## Follow-up: reverse-order multi-instance disposal and retry

Added `TestEvaluationContextCloseDisposesInstancesInReverseOrderAndRetriesFailedSibling`. The test registers three class instances in construction order, injects a one-shot panic into the middle instance's WithEvents unsubscribe callback, and verifies that `EvaluationContext.Close` disposes in reverse registration order, continues cleaning the remaining sibling, retains only the failed instance, and retries only that instance on the next Close. This exercises the boundary between per-instance WithEvents retry ownership and the context-level class registry.

Regression test commit: 16ef278699622971a22fca84d7cb6fd7a158b76b.


## Follow-up: cross-instance and circular Class_Terminate release

Added `context_close_cross_instance_terminate_release_test.go` to exercise Class_Terminate callbacks that call `EvaluationContext.ReleaseObject` on another instance already present in the Context.Close snapshot. The one-way case verifies the target is disposed exactly once even though the outer snapshot later reaches the same pointer, and that the Context registry is fully drained.

A second regression case creates a two-instance release cycle. The active-disposal guard must return `ErrClassInstanceDisposalInProgress` rather than recurse indefinitely or deadlock. Both instances still complete their owned-resource cleanup, the lifecycle diagnostic prevents Context.Close from declaring success on that pass, and a subsequent Close completes without replaying either one-shot Class_Terminate callback.

Regression commits: `f2bc32f8f396067370440f135aba4adc48bf7e51` (one-way cross-instance release), `7744ff0aaed110726cd785ca0871187ec8423d7f` (circular release coverage).


## Follow-up: reject instance creation during Class_Terminate teardown

Added `TestEvaluationContextCloseRejectsInstanceCreationDuringClassTerminate`. `EvaluationContext.Evaluate` checks `ensureOpen`, so construction attempted from a Class_Terminate callback while the context is closing is rejected with `ErrEvaluationContextClosed`. The test verifies the error remains discoverable through `ErrClassTerminateFailed`, no late instance enters the registry, the one-shot terminator is not replayed, and a subsequent Close completes teardown. This confirms the intended lifecycle boundary rather than assuming callbacks can extend the initial Close snapshot.

Regression commits: `182e6e2aa214a90a1dcbc49b4cab1d8f752e901b` (initial scenario probe), `7e67bbac9d70cb0649859b90b62f9a9d4dcb613c` (corrected teardown-boundary regression).


## Follow-up: Context.Close and retained class Host ByRef recovery

Added `TestContextCloseRetainsClassTerminateByRefRecoveryForContextRetry`. During `Class_Terminate`, the active receiver publishes a Host ByRef restore obligation. The first restore attempt fails while Context.Close is disposing the instance; the instance remains registered and dependent context resources remain available. The test then uses the public `EvaluationContext.RetryHostByRefCompensations` API while the context is in retryable closing state, verifies the failed task remains observable, retries successfully, and finally completes Close. It asserts the original Class_Terminate callback is not replayed and the Host restore is attempted exactly twice (one failure, one success).

Regression commits: `4eaba2f87b91ad165a69a5ff4d14829491b6612d` (initial scenario), `73e5711adb8d9b4a7ddf8220b2c35965057e7d76` (use the active termination receiver).
