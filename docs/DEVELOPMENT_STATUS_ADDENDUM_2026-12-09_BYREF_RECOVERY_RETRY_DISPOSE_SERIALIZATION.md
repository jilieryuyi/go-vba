# Development status addendum — recovery/Dispose serialization

Date: 2026-12-09

## Added

- [x] Overlapping recovery retry is rejected while a Host callback is active.
- [x] Dispose is rejected while recovery is active.
- [x] The blocked callback is not replayed by a competing retry.
- [x] The instance remains undisposed until the callback returns.
- [x] Dispose succeeds after the recovery queue drains.

Test: `TestByRefRecoverySerializesRetryAndBlocksDisposeUntilCallbackReturns`.

Commit: `4773ff2`.

## Validation pending

- [ ] gofmt
- [ ] focused test, repeated
- [ ] race detector
- [ ] full tests
- [ ] vet
- [ ] Windows native Automation

No successful test run is claimed.
