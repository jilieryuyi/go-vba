# Development status addendum — recovery lease teardown

Date: 2026-12-09

## Added coverage

- [x] Class disposal refuses to cross a retained recovery-lease barrier.
- [x] Context.Close retains a real constructed class instance while its recovery lease remains held.
- [x] A completed Host restore is not replayed when only lease release remains.
- [x] Context recovery can be retried while teardown is sealed but not yet complete.
- [x] Final disposal and Context.Close complete after the retained lease is released.
- [x] Class_Terminate is not replayed during disposal retry.

Tests:
- `TestClassDisposeWaitsForRecoveryLeaseReleaseWithoutRepeatingRestore`
- `TestContextCloseRetainsConstructedClassUntilRecoveryLeaseReleaseCompletes`

Commits: `7756ca5`, `40a9ad9`.

## Validation pending

- [ ] gofmt
- [ ] focused tests
- [ ] full tests
- [ ] race detector
- [ ] go vet
- [ ] Windows native Automation

These are committed regression tests, not verified passing results. No production runtime code changed.
