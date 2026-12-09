# Development status addendum — ByRef recovery panic retry

Date: 2026-12-09

## Added coverage

- [x] Host restore callback panic becomes a returned recovery error.
- [x] Panicking task remains retained and marked Failed/Panic.
- [x] Restore is not falsely marked complete.
- [x] Recovery-active gate is released after panic.
- [x] Dispose remains blocked while the recovery obligation is pending.
- [x] A later retry completes and allows Dispose.

Test: `TestByRefRecoveryPanicRetainsTaskClearsGateAndKeepsDisposeBlocked`.

Code commit: `d23a01e`.

## Validation pending

- [ ] gofmt
- [ ] focused panic and concurrency tests
- [ ] race detector
- [ ] full tests
- [ ] vet
- [ ] Windows native Automation

No successful test run is claimed.
