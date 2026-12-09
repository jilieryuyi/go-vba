# 2026-12-07 — Host For Each Enumerator Lifecycle

## Runtime contract

Added the optional `runtime.EnumeratorCloser` interface:

```go
type EnumeratorCloser interface {
    Close() error
}
```

The existing `runtime.Enumerator` interface remains unchanged. Arrays and
legacy Host enumerators therefore require no implementation changes. A Host
adapter that owns an external cursor, COM enumerator, file handle, or similar
resource may implement the optional closer. Its Close method should be
idempotent and safe to retry after an error.

## Interpreter behavior

The Host-backed For Each execution path now:
- closes an optional closer on normal exhaustion;
- closes it on direct Exit For;
- closes it when a resumed body continuation consumes Exit For;
- retains a retryable cleanup callback when iteration, assignment, or body
  execution fails, so an abandoned recovery path can still be cleaned during
  EvaluationContext.Close;
- retries a failed terminal Close during context teardown.

The exact enumerator remains alive while a Resume continuation is pending.
The interpreter does not close it merely because a VBA error was raised.

## Regression coverage

Added tests for:
- normal exhaustion and Exit For both closing exactly once;
- failed Close being retained and retried by EvaluationContext.Close.

The existing Host-backed nested Exit For and GoSub tests continue to cover
which loop owns the exit and whether the enumerator advances past that point.

## Verification

GitHub Actions has repeatedly failed before runner allocation (zero workflow
steps). No Go test pass is claimed until a runner executes the Go 1.23 suite.

## Resume behavior for release failures

A failed terminal `Close` is itself a resumable loop-boundary failure. The
interpreter now saves a loop continuation that retries only `Close`; it does
not re-evaluate the collection expression, call `VBAForEach` again, or replay
the already completed loop body. `Resume Next` skips that cleanup error while
the context retains the failed release callback for teardown.

Regression coverage now includes both paths:
- `Resume` retries the failed Close exactly once without replaying loop work.
- `Resume Next` advances past the completed loop and leaves the failed Close
  obligation for `EvaluationContext.Close`.
- Transient `Next` errors verify the enumerator remains open across both
  `Resume` and `Resume Next`, then closes exactly once after exhaustion.

## Cleanup ownership

Enumerator cleanup retries now use a dedicated
`pendingEnumeratorCleanup` queue on EvaluationContext rather than sharing
the Host ByRef lease queue. This keeps error reporting and ownership explicit
and lets context teardown retry enumerator resources independently.

## Nested enumerator ownership and teardown order

Added nested Host-backed For Each coverage for both normal completion and an
inner Exit For. Each inner enumerator must close exactly once while the outer
enumerator remains usable; the outer enumerator closes only after its own
iteration completes.

A second regression makes the inner enumerator's first Close fail. The outer
loop then unwinds with its own cleanup obligation retained. Context teardown
retries in acquisition-stack order (inner before outer), and removes both
obligations after successful release.

## GoSub boundary and adapter contract

Added a procedure-level regression in which a nested GoSub issues Exit For
from an inner Host-backed loop. The test verifies that only the inner
enumerator is closed for each outer iteration, the outer enumerator continues
to exhaustion, and GoSub/resume state does not leak.

The Host Adapter guide now documents the internal For Each provider contract:
per-loop enumerator ownership, stable exhaustion, optional retry-safe Close,
Resume preservation, nested release order, and the distinction between this
internal protocol and the root package's public API.


## 2026-12-10 — Partial acquisition rollback

A `ForEachProvider.VBAForEach` implementation can return a non-nil Enumerator together with an error after partially allocating a host cursor. The interpreter previously returned the provider error immediately and abandoned that resource.

The execution path now detects this partial result. If the Enumerator implements `runtime.EnumeratorCloser`, it attempts immediate rollback under the standard cleanup panic boundary. If rollback fails, the same release obligation is retained in the Context-owned Enumerator cleanup queue for `EvaluationContext.Close` retry. The provider's original error remains discoverable through error wrapping/joining, including when rollback also fails.

Regression tests cover successful immediate rollback (no redundant Close at Context.Close) and transient rollback failure (one retry during Context.Close).

Commits: `72b2221dde910b58f3fc22f65111b8bf858f921b`, `8c2398f9cb2ab1f1640b04353a748c1f896c997c`.


## 2026-12-10 — Enumerator cleanup reentrancy and panic retry

Extended the For Each lifecycle regression suite around the Context-owned cleanup queue:

- An Enumerator.Close callback that re-enters EvaluationContext.Close receives the existing reentrant-close error rather than starting a nested teardown.
- If that callback registers another Enumerator cleanup while the current queue batch is detached, the new obligation remains in the live queue. The first Close stops at the cleanup dependency barrier; the next Close executes the late obligation without repeating the already successful Enumerator.Close.
- An Enumerator.Close panic is captured by the standard cleanup panic boundary, remains pending, and is retried by the next Context.Close.

Commits: `d475e18a9b559e991a1577ea6465708527fad466`, `3509b86c3bd1943ee60869fbff7f1ec0b18cfb70`.


## 2026-12-10 — Terminal enumerator release regression coverage

Added focused interpreter tests for the two terminal loop paths that own a Host enumerator release:

- Exhausting a Host-backed For Each loop calls `EnumeratorCloser.Close` exactly once; a later `EvaluationContext.Close` must not repeat it.
- `Exit For` also closes the active enumerator exactly once, and subsequent context teardown must not issue a duplicate release.
- A transient failure from the terminal `Close` remains visible from `Execute`; the failed callback is transferred to the Context-owned enumerator queue and a later `EvaluationContext.Close` retries it exactly once.

Commit: `e1304399b2ffcb2cb8468dae0354680c21ba0105`.

The latest recorded Actions run for the preceding commit completed with both jobs marked failed but exposed zero steps and no job log URL. The new test commit therefore still requires an actual runner execution; no local or CI pass is claimed.


## 2026-12-10 — Terminal Close recovery through VBA error handling

Added explicit interpreter regressions for terminal Host enumerator release failures under VBA error handling:

- `Resume` retries only the failed enumerator `Close`. The completed loop body is not replayed, and a later context teardown does not issue another release after the retry succeeds.
- `Resume Next` advances beyond the completed loop without retrying the failed release inline. The context retains the cleanup obligation and releases the enumerator during `EvaluationContext.Close`.

These tests pin down the distinction between retrying a failed terminal operation and skipping it while preserving resource ownership. They complement the existing tests for transient `Next` failures, which keep the same enumerator alive during recovery.

Commits: `68842a1a4ba14b9ce77588303bb02b6441de8f4c`, `b2ac6a4062b263fcb3c1eb24d64aed174c79b240`.

Verification: the previous push run is reported as failed, but GitHub exposes no steps or downloadable job logs. No successful test run is claimed for this change; the new tests need execution on a functioning runner.


## 2026-12-10 — Partial provider acquisition panic rollback

Added a regression for a Host `VBAForEach` provider that allocates and returns an Enumerator together with an acquisition error, followed by a panic from the Enumerator's first `Close` attempt.

The test verifies that:

- The original provider error remains discoverable through `errors.Is` even when rollback cleanup also panics.
- The partially acquired Enumerator's cleanup obligation is transferred to the `EvaluationContext` instead of being lost.
- `EvaluationContext.Close` retries the same release callback and completes the cleanup after the transient panic.

Commit: `d9de356ca8ae3c423fa0d8f7c41a09c6864477c2`.

Verification: this commit still needs execution on a working GitHub Actions runner; no test pass is claimed.


## 2026-12-10 — Enumerator teardown precedes backing Host lease release

Corrected the EvaluationContext external-resource teardown order. Host-backed For Each enumerators are now closed before Host ByRef leases are released. This is the safe reverse-acquisition order when an enumerator/cursor uses storage or adapter state protected by a lease: the cursor gets its final Close attempt while the backing lease is still alive. Both resource classes still drain before class termination and dependent environment teardown.

Added `TestContextCloseReleasesEnumeratorsBeforeBackingHostLeases`, which asserts the exact callback order and verifies that all dependency tokens are completed.

Commits:
- `0fc2a856d8657a85b6756ed3dec1aea0e7eae2b1` — reorder teardown phases.
- `07231ddfef422f938c22ec5d3ab4906439b7eefa` — add ordering regression test.

Verification: GitHub Actions results were not available at the time of this update; no test pass is claimed.


## 2026-12-10 — Token-level cleanup dependency graph

Extended CleanupDependencyRegistry beyond owner counts into explicit token-to-token teardown dependencies. AddCleanupDependency(dependent, prerequisite) means the dependent resource must complete cleanup before the prerequisite resource may be released. The registry now:

- supports one dependent resource referencing multiple prerequisites;
- supports multiple dependents sharing one prerequisite;
- blocks prerequisite token completion while any dependent remains pending;
- removes edges when the dependent completes;
- rejects self-dependencies and transitive cycles;
- validates forward and reverse dependency indexes as part of registry invariants.

Added regression tests for two enumerators sharing one Host lease, an enumerator requiring multiple leases, blocked early completion, successful dependency draining, and cycle rejection.

Commits:
- `30eacdc8d886e64ce259866e1b18fb2a298571bf` — dependency graph implementation.
- `f13e81253c6a97043ed59c23b48a75a2175c2175` — shared-resource and cycle tests.

Important limitation: this establishes an enforceable registry contract, but existing context queue callbacks are not yet automatically wired to declare every real-world resource edge. That integration is the next implementation step. No Go test pass is claimed; Actions results need verification.


## 2026-12-10 — Wire Enumerator/Host Lease edges into Context teardown

Connected the token dependency graph to the actual retry queues.

- When an Enumerator cleanup obligation is retained, it is linked to every already-pending Host ByRef Lease token.
- When a Host ByRef Lease is retained later (the common invocation-defer handoff order), it is linked to every still-pending Enumerator token. This closes the ordering gap where the Enumerator was queued before its backing lease became a Context-owned retry obligation.
- Context teardown now checks token readiness before invoking Enumerator and Host Lease cleanup callbacks. A prerequisite callback is retained and retried rather than being invoked while a dependent remains pending.
- Multiple Enumerators can therefore share one Lease; a failed close of any one of them keeps that Lease alive. The reverse handoff order and shared lease case are covered by Context.Close integration tests.

Regression tests:
- `TestContextCloseEnforcesEnumeratorDependenciesWhenLeaseIsRetainedFirst`
- `TestContextCloseLinksEnumeratorsToLeaseRetainedAfterEnumerator`

Commits:
- `68dcfe5cbb05309d9d1a115a1d44d78a70c7f0ef` — wire both retention orders into dependency registration.
- `26cb351119cc9f23fde4897aefc6d02f8053db2c` — test real Context.Close ordering and shared leases.
- `a902490ff9167647996b132e081277d00912138c` — preserve any tracked queue entry whose token still has dependents.

Validation: GitHub Actions has not yet provided a run for these commits. The new Go tests have been committed but are not claimed as executed or passing.


## 2026-12-10 — Dependency graph diagnostics

Added a stable, detached `CleanupDependencyRegistry.DependencyEdges()` snapshot. Each edge reports the dependent and prerequisite token IDs plus their current owners, sorted deterministically by token ID. Owner transfers are reflected in subsequent snapshots without changing edge identity.

Integrated the edge snapshot into `EvaluationContext.CleanupDiagnostics()` as `DependencyEdges`, alongside the existing pending-token and event history. This makes a blocked teardown explainable as a concrete relationship (for example, Enumerator token N must complete before Host Lease token M), rather than only an owner count.

Regression coverage:
- `TestCleanupDependencyEdgeSnapshotIsStableSortedAndTracksOwnerTransfer`
- `TestContextCleanupDiagnosticsExposeLiveEnumeratorLeaseEdges`

Commits:
- `e999a171831a601b62e560aaf375b909fffd95e9` — expose deterministic dependency edge snapshots.
- `86032d6880f4aafb4007fbaf15a85788b8dcac6c` — include edges in Context diagnostics.
- `f397c8e3ab64b645af6d20b948932d8af32decd7` — test registry edge snapshots and transfers.
- `a1881956b5cb88e24ecc709168dabbfe7ecfcf94` — test Context diagnostics across retry and completion.

Validation: Actions status and local Go execution still require confirmation; no test pass is claimed in this log entry.


## 2026-12-10 — Readiness guard across retained cleanup queues

The dependency registry can reject completion of a prerequisite token while dependents remain pending. To prevent a queue callback from releasing the underlying resource before that rejection is discovered, added a shared `requireCleanupTokenReady` guard and applied it before cleanup callbacks for:

- tracked callback obligations, including Host transaction cleanup;
- Clone rollback retry handles;
- temporary Variant object-reference cleanup;
- persistent l-value snapshot cleanup;
- tracked Environment closure, including procedure frames and Environment retry ownership.

Enumerator and Host ByRef Lease queues retain their existing explicit checks and resource-specific diagnostics. Untracked legacy callbacks preserve their previous behavior.

Added `TestRequireCleanupTokenReadyBlocksPrerequisiteBeforeCallback` to cover blocked prerequisites, ready dependents, nil/untracked tokens, and readiness after dependent completion.

Commits:
- `04e63aaacc06a6831d438a79069e5a406fbbc8ed` — apply the shared readiness guard before remaining cleanup callbacks.
- `f8bafecc5eb58a28d3eabf4c37ee50b352f5a77a` — test readiness transitions and legacy nil-token behavior.

Validation: the changes are committed, but no local Go test execution or successful Actions run is available yet.


## 2026-12-10 — Managed Environment parent dependencies

Mirrored the existing Environment child-before-parent lifetime rule into the context cleanup dependency graph. Before closing a scope, Context now links its cleanup token to the direct parent token when that parent is also managed by the same EvaluationContext (root/current variables, module variables, module or procedure Static locals, or a retained procedure frame).

The managed-scope check is intentional: an Environment may have a lexical parent owned by an external caller. Such a parent is not registered as a Context cleanup obligation and is not pulled into Context teardown.

A failed child close transfers its token to the Environment retry owner while preserving the child-to-parent edge. The shared readiness guard therefore prevents the parent cleanup callback from running until the child retry succeeds. Completing the child removes the edge, allowing the parent phase to proceed.

Extended `TestEvaluationContextCloseRetainsStaticParentsUntilStaticRetrySucceeds` to assert the live retry-owner-to-parent edge after the first Close and verify that no stale edges remain after successful retry.

Commits:
- `6ab5c7add9e497e0d5351e634cf3ee9f3353fa28` — register managed Environment child-to-parent dependencies.
- `5db7ae1e6d4c727679326abaa0986bb67e7ee403` — verify dependency retention and removal across retry.

Validation: changes are committed; local Go tests and GitHub Actions still require execution/confirmation.


## 2026-12-10 — Class Instance to project Environment dependencies

Each Context-owned Class Instance now receives a stable `context:class-instance` cleanup token at construction. When its field Environment is rooted in an Environment managed by the same EvaluationContext, the instance token is registered as a dependent of that project Environment token.

This makes the existing teardown invariant explicit in the shared dependency graph: Class_Terminate, WithEvents detachment, temporary argument cleanup, ByRef compensation, Static cleanup, and field cleanup must finish before the project root can be released. The instance token remains pending while disposal is blocked or retryable and is completed only when the instance is successfully unregistered after disposal.

Extended `TestEvaluationContextCloseDuringClassDisposalRetainsInstanceForRetry` to assert that a blocked Class disposal exposes the Class Instance -> project Environment edge and that the edge disappears after successful disposal.

Commits:
- `e675f86f509d630789ded8db223bad5701e120ce` — attach stable cleanup token to each Class Instance.
- `f626fea461b2f14193d2e7365b40f766075bd787` — link Class Instance cleanup to its managed project Environment.
- `45ea994ecb6210ed0ca3ebde2ba4b8381d718d93` — test dependency retention during blocked disposal and removal after completion.

Validation: committed changes are present on main; local Go tests and GitHub Actions execution remain unconfirmed.
