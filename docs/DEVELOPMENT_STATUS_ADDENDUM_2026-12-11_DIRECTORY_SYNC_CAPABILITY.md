# Development status addendum — directory sync capability

## Platform durability audit

The existing platform split is explicit:

- Unix builds open the directory and call `File.Sync()`; failures are returned to the caller.
- Non-Unix builds use a portable no-op because Go's portable file API does not provide a reliable directory-fsync operation. The marker/checkpoint file itself is still synced, but directory-entry durability is not guaranteed.

A nil result from the non-Unix fallback must therefore not be interpreted as proof of power-loss durability.

## Implementation

- Added `walSnapshotDirectorySyncSupported()` in both platform implementations.
- Added `(*FileHostArgumentTransactionMutationBatchRecoveryLeaseStore).DirectorySyncSupported()` so adapters and diagnostics can inspect the actual guarantee of the current build.
- Clarified comments on the non-Unix fallback: it is best-effort, not a durable directory sync.
- Added tests that verify capability reporting matches the platform implementation and that a nil store reports no capability.

This is deliberately a capability-reporting change, not a claim that Windows directory flushing has been implemented. A platform-native Windows implementation still needs dedicated API-level validation before it can advertise the stronger guarantee.

## Commits

- `1c8b13d` — report Unix directory-sync capability.
- `832fa94` — clarify non-Unix best-effort semantics.
- `4994757` — test the platform capability contract.
- `f91a643` — expose capability on the file lease store.
- `123b349` — test lease-store capability reporting.

## Validation

The changes are committed to `main`. CI runner allocation has been unreliable; check the workflow result before treating tests as executed. No successful test run is claimed here.
