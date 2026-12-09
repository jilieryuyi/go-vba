# Development status addendum — reject invalid WithEvents subscriptions

Date: 2026-12-09

## Change

- `bindWithEvents` now rejects a host EventSource that returns `(nil, nil)` from either subscription method.
- The public `EvaluationContext.SubscribeEvent` API applies the same validation, so callers outside VBA `WithEvents` cannot receive a nil unsubscribe function with a nil error.
- The failure is reported as an explicit contract error before the nil callback can enter the instance's unsubscribe queue.
- The existing rollback path is reused, so subscriptions successfully created for earlier event procedures are still removed and failed cleanup remains retryable.
- Added `TestWithEventsRejectsNilUnsubscribeAndRollsBack` for the legacy EventSource contract and `TestWithEventsRejectsNilAutomationUnsubscribe` for AutomationEventSource. Both verify a clear error, no published generation, and no bogus retained subscription entry.

## Commits

- Runtime guard: `7dceec792d73e00b13abcbff89024a7ab3c9704f`
- Legacy regression test: `9b8e3372590d38291fec39d70aa5e173543591b9`
- Automation regression test: `3287cba3869d6f35e5f55d23a4b9010962ca721f`
- Partial rollback regression test: `33d3fa7de0c27242649a94761641a7542b80882f`
- Public API guard: `29d1e08c7a90019be9a4f53d052d24033d5e65e0`
- Public API regression test: `cc0702586bebb98afb9658c57c9f45d892c159f0`

## Validation

- The earlier reentrant replacement workflow still has no usable job logs; do not treat its failure status as evidence about this change.
- No local Go execution is claimed. Await fresh CI diagnostics, then run focused WithEvents tests, `go test ./...`, `go test -race ./...`, and `go vet ./...`.

## Next

- Multi-event rollback is now covered: an earlier event subscription succeeds, a later event returns a nil unsubscribe callback, and the earlier callback is invoked exactly once. The binding generation remains unpublished.
- Audit multi-event partial subscription rollback when a later subscription fails or violates the unsubscribe contract.
- Continue the subscribe-time reentrancy investigation separately. The current lock remains held while the adapter's Subscribe method executes; changing that safely requires an explicit in-progress transition protocol rather than a blind unlock.

## Architecture

GoVBA remains a VBA language runtime. Office document behavior stays behind the host adapter and will later integrate with the user's existing Go Office kernel.

## Late rollback ownership handoff

A race existed when a rollback callback failed after `detachWithEvents` had already taken its cleanup snapshot. The rollback path could append that callback after the snapshot, leaving a cleanup obligation queued after the disposal pass had finished.

- `rollbackWithEventsSubscriptions` now serializes failed-callback publication with the detach snapshot using `withEventsMu` followed by `eventMu`, matching detach's lock order.
- If disposal has already started, the rollback path immediately invokes a new detach pass after releasing both locks. Adapter callbacks are never invoked while either lock is held.
- Added `TestRollbackFailureAfterDetachSnapshotIsImmediatelyRetried`, which exercises reentrant rollback from a detach callback and verifies that the late failed cleanup is retried and no callback remains queued.
- Implementation: `c3e1805e6d4d2c57801cdd5c512282f21a6d4c7e`
- Regression test: `9f59424b443d69a8c209d4914457ec0eb0c615e1`
- Test fixture correction: `f5386fa52fcc02dce162dc3019459bb5da6e8668`

Validation remains pending: no local Go test execution is available in this turn. Existing CI runs have reported failures without exposing job steps or logs, so their cause remains unknown.

- Added a barrier-controlled concurrent regression, `TestConcurrentRollbackAfterDetachSnapshotDoesNotStrandCleanup`: detach pauses inside an already-snapshotted adapter callback while a second goroutine publishes a failed rollback obligation. The rollback path must trigger a second detach pass, retry the obligation, and leave no retained callbacks.
- Concurrent regression commit: `39b29b7d0e51a154408dd2965deecdcfc6ccd684`.

## Subscribe-time callback publication gate

Added `TestWithEventsRejectsCallbackRaisedBeforeBindingPublication` using an adapter that invokes its event handler synchronously from `SubscribeEvent`. The test asserts that the callback is rejected while the candidate generation is not yet published, then accepted after the binding commits. This protects the existing generation gate while the larger Subscribe-outside-lock transaction refactor is designed.

- Regression commit: `af571c3ec12aee6c1b500802839e4fa30b790693`.
- The test is committed but has not been executed locally. CI validation is pending; recent runs expose failures without accessible job logs.
