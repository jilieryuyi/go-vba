# GoVBA — identity-safe temporary COM event sink leases

Date: 2026-12-11

## Problem found

The legacy `AddRefPointer() (uintptr, error)` / `ReleasePointer(uintptr)`
API identifies a temporary reference only by the COM interface pointer. Multiple
AddRef calls on one sink return the same pointer. Consequently, a duplicate
release of one logical lease can consume another outstanding lease while the
aggregate reference count remains nonzero. The pointer alone cannot encode
which AddRef operation the caller owns.

## Change

Added `NativeAutomationEventSinkLease` and `(*NativeAutomationEventSink).AcquireLease()`.
Each lease has its own release state and exposes a borrowed pointer while live.
Its Release method can be attempted only once. If the native Release fails, the
sink's existing pending-release queue assumes retry ownership; the lease is
consumed and cannot accidentally release a second lease. The old pointer API
remains available for compatibility.

Added Windows regressions:
- `TestNativeAutomationEventSinkLeaseIdentityPreventsCrossLeaseDoubleRelease`
  acquires two leases sharing one pointer, double-releases the first, and
  verifies the second COM reference remains intact.
- `TestNativeAutomationEventSinkLeaseReleaseFailureTransfersRetryOwnershipToSink`
  injects a native Release failure and verifies ownership is retained by the
  sink's retry queue and drained by Close.

## Commits

- `afbaaed1e5be642a6914b288209adcbcf2cf5a5a` — add identity-safe lease API.
- `56d8931cd1d077b8c3b50fe546ef9f91eea3d06b` — add lease identity/retry tests.
- `762eb8cdadc0c6d643a8a9b5c8d23815252a3102` — harden test fixture cleanup.

## Validation status

Not executed. Do not infer gofmt, compilation, tests, race checks, or Windows
native correctness from commits. The current Actions environment has repeatedly
failed before runner assignment; verify the latest job's runner and step records.
Required checks include focused Windows tests, full Go tests, race, vet, and
Windows amd64 build/test on a real Windows runner.
