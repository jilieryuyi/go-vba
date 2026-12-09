# Development status addendum — reject invalid WithEvents subscriptions

Date: 2026-12-09

## Change

- `bindWithEvents` now rejects a host EventSource that returns `(nil, nil)` from either subscription method.
- The failure is reported as an explicit contract error before the nil callback can enter the instance's unsubscribe queue.
- The existing rollback path is reused, so subscriptions successfully created for earlier event procedures are still removed and failed cleanup remains retryable.
- Added `TestWithEventsRejectsNilUnsubscribeAndRollsBack` for the legacy EventSource contract. It verifies the assignment fails with a clear diagnostic and does not publish a generation or retain a bogus subscription entry.

## Commits

- Runtime guard: `7dceec792d73e00b13abcbff89024a7ab3c9704f`
- Regression test: `9b8e3372590d38291fec39d70aa5e173543591b9`

## Validation

- The earlier reentrant replacement workflow still has no usable job logs; do not treat its failure status as evidence about this change.
- No local Go execution is claimed. Await fresh CI diagnostics, then run focused WithEvents tests, `go test ./...`, `go test -race ./...`, and `go vet ./...`.

## Next

- Add equivalent coverage for `AutomationEventSource.SubscribeAutomationEvent` returning a nil unsubscribe function.
- Audit multi-event partial subscription rollback when a later subscription fails or violates the unsubscribe contract.
- Continue the subscribe-time reentrancy investigation separately. The current lock remains held while the adapter's Subscribe method executes; changing that safely requires an explicit in-progress transition protocol rather than a blind unlock.

## Architecture

GoVBA remains a VBA language runtime. Office document behavior stays behind the host adapter and will later integrate with the user's existing Go Office kernel.
