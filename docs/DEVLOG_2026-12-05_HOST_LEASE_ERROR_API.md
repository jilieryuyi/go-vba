# 2026-12-05 — Public Host lease lifecycle errors

## Changes

- Exported root-package aliases for `HostArgumentLeaseReleaseError`, `HostArgumentInvocationPanicError`, `HostArgumentAdapterPanicError`, `HostArgumentLeaseAcquireError`, and `HostArgumentLeaseAcquirePanicError`.
- Added `TestPublicSessionExposesHostLeaseReleaseError`: the VBA ByRef write commits successfully, then lease release returns an error. The test verifies `errors.As`, `WritesCommitted == true`, exactly one release attempt, and that the Host value remains committed.
- Updated `docs/HOST_ADAPTER.md` with the public error surface and retry guidance. A release failure after commit must not be mistaken for a failed write that is safe to retry.

## Verification

Go 1.23.2 is installed, but the environment cannot resolve GitHub DNS to obtain a source checkout. No local gofmt/compile/test/race/vet result is claimed. Inspect Actions runner allocation before treating CI as test evidence.

## Next

- Add public API tests for lease acquisition failure after earlier acquisitions, including cleanup error aggregation and panic paths.
- Consider a batch transaction API only after defining snapshot isolation, transaction identity, and failure-atomic commit semantics. Sequential CAS across independent stores must remain documented as non-atomic.
