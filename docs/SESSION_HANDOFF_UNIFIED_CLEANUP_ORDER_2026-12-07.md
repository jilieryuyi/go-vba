# GoVBA session handoff — unified cleanup ordering — 2026-12-07

## Project invariants

- Repository: `jilieryuyi/go-vba`, branch `main`.
- Implement the VBA language/runtime in Go; do not rebuild the user's existing Go Office kernel.
- Office integration remains a future adapter layer.
- Prefer substantial code + regression-test batches; do not claim tests passed unless actually run.

## Current implementation

`internal/runtime/automation_owned_reference.go` now gives both transaction cleanup classes one acquisition-order sequence:

- `pendingOrder` tracks `*AutomationOwnedValue`.
- `pendingCloneOrder` tracks `*AutomationCloneError`.
- Both allocate from `nextPendingOrder`.
- `RetryCleanupStatus` merges detached queues and invokes cleanup in descending sequence order.
- Failed obligations preserve their sequence through retry; successful obligations discard it.
- Clone cleanup insertion remains deduplicated by error pointer identity.

Regression:
- `internal/runtime/automation_owned_reference_mixed_cleanup_order_test.go`
- Confirms clone acquired first + owner acquired later => owner released first, then clone, on both initial pass and retry.

Commits:
- Production ordering: `8f30b2e51411693d8733b41aa61d97595fcef17a`
- Mixed-order regression: `a41550e839ac01d60b0423a1c482a22897246b14`
- Devlog: `7d2f9fcdf192c68d1be5b014f88623e7a9753cef`

## Validation

No local gofmt/build/test/race/vet execution was performed. CI status must be checked; runner allocation failures are not code-test results.

## Next steps

1. Add cross-class reentrancy tests: owner Release enqueues clone cleanup and clone rollback enqueues an owner.
2. Ensure cleanup status sees obligations queued during callbacks and does not report completion prematurely.
3. Inspect panic recovery semantics across both cleanup classes.
4. Then extend ownership propagation into interpreter call frames / ByRef argument scopes.
