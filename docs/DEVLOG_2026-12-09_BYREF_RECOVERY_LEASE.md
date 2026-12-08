# P10-7 — retained Host ByRef recovery leases

Date: 2026-12-09

## Implementation

- Added optional `runtime.ArgumentReferenceRecoveryLease` and public `govba.HostArgumentRecoveryLease`. This capability is separate from invocation-scoped `ArgumentReferenceLease` / `HostArgumentLease`.
- When a compensation write fails and a recovery task is retained, the interpreter attempts to acquire a recovery lease before the invocation returns. Acquisition errors and panics are reported in the compensation error chain; the task remains retained for explicit reconciliation.
- The retained release callback stays with the task until the restore succeeds. A release error or panic leaves the task pending with `HostByRefCompensationFailureReleaseError` and a `restoreCompleted` marker. Retrying that task retries only lease release and does not repeat the already successful restore write.
- Public Host argument adapters preserve this optional capability for scalar and array references, including transaction-wrapped arrays.
- Legacy adapters that do not implement the capability retain existing behavior; they must continue to guarantee the lifetime of retained reference objects and their backing storage themselves.

## Regression coverage

- Updated `TestHostClassByRefFailedCompensationCanBeRetried` to use a recovery-lease reference and assert acquisition/release exactly once around a real failed-writeback compensation flow.
- Added `TestHostByRefRecoveryLeaseReleaseRetriesWithoutRewriting` to verify that a transient release failure does not cause a second restore write.

## Contract

A successful `AcquireArgumentRecoveryLease` must return a non-nil release callback. The callback must be retry-safe: nil means the lease is fully released; a non-nil error means the lease remains held and the same callback may be retried. An adapter must not expose an ambiguous release operation through this interface.

## Commits

- Runtime capability: `2024308`
- Public adapter capability: `f6a598c`
- Retained lease runtime: `65396a1`
- Regression tests: `26b91b7`
- Adapter composition: `5f13883`
- Panic-safe acquisition: `a75a6c9`

## Verification

CI jobs have repeatedly reported failed conclusions without returning steps or logs. Treat this work as unverified until a Go 1.23 runner provides actual output.
