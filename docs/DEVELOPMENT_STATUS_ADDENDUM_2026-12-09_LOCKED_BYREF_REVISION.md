# Development status addendum — locked ByRef revision verification

Date: 2026-12-09

## Implemented

- `AutomationDispatchReferenceSet.WriteBack` now carries the revision captured at Bind into the scoped caller-storage write.
- When a reference provides both `DispatchReferenceVersion` and `DispatchReferenceWriteLeaseProvider`, the acquired lease must also expose `DispatchReferenceWriteLeaseVersion`.
- The runtime compares the current revision while the lease is held and before invoking Write. A mismatch aborts publication and closes the lease.
- A versioned lease that omits the locked-revision capability is rejected before Write; this prevents a false claim that the unlocked preflight is race-free.
- Added regression coverage for a concurrent mutation between preflight and lease acquisition, plus missing locked-revision capability.

## Verification boundary

- Source and regression tests have been committed.
- GitHub Actions returned no push workflow run for the latest commit. No successful compile/test result is available from CI.
- This change closes the check-to-lease gap only for versioned references that provide a compliant lease. Legacy non-lease references retain the documented optimistic preflight limitation.
- This is per-reference publication protection, not an atomic multi-argument transaction.

## Next

Inventory concrete production `DispatchReference` implementations and determine which can provide an apartment-safe lease with locked revision. Add adapter-level tests only for actual backing-storage types, not only fixtures.
