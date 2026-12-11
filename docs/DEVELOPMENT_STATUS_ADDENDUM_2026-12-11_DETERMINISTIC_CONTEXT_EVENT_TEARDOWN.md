# Deterministic Context event subscription teardown — 2026-12-11

## Finding

Audited `EvaluationContext.closeEventSubscriptions`. It snapshots the registry safely and invokes adapter callbacks outside the registry mutex, but iterated the snapshot map directly. Go map iteration order is unspecified, so host-visible unsubscribe order and the order in which cleanup failures are aggregated could vary between runs.

## Change

- Sort subscription IDs ascending after taking the snapshot.
- Invoke unsubscribe callbacks in registration-ID order.
- Continue deleting successful subscriptions and retaining failed ones as before.
- Added `TestCloseEventSubscriptionsUsesRegistrationOrder`, which inserts IDs out of order and asserts deterministic callback order and an empty registry after success.

This change does not alter callback locking or retry ownership semantics.

## Commits

- `720aabc754f5486819d9f4a91ed10c6118ccd73e`: deterministic teardown ordering.
- `4989201674bfe86541dea2b12d1082d38de9372f`: ordering regression test.

## Validation

No local test execution was available. The current GitHub Actions environment has been failing before runner assignment (runner ID 0, no steps); do not interpret that as a code/test failure or success.

## Next

- Inspect Context.Close ordering across all cleanup registries for other map-driven host callbacks.
- Verify stable ordering does not conflict with explicit dependency ordering in the cleanup dependency registry.
- Run targeted tests and race detection once a runner is assigned.
