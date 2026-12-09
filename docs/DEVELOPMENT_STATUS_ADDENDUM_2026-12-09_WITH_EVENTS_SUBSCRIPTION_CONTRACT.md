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
