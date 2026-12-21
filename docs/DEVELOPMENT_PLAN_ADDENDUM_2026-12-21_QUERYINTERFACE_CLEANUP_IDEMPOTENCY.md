# 2026-12-21 — QueryInterface compensating cleanup retry idempotency

## Incremental plan

- [x] Audit the existing `TestNativeAutomationQueryInterfacePanicReleasesPartialOutput` regression and its retained `NativeAutomationQueryInterfaceError.Cleanup` obligation.
- [x] Preserve the initial compensating `IUnknown::Release` panic and successful retry scenario.
- [x] Call `RetryCleanup` again after successful cleanup and assert the output interface is not released a second time.
- [x] Keep the regression in `internal/runtime/automation_native_reference_release_retry_windows_test.go`; no new test file.
- [ ] Run focused Windows amd64 native-reference tests on an actual runner.
- [ ] Recheck Windows Vet/checkptr, Linux full/race/Vet, and Windows amd64/arm64 cross-compilation when Actions provides jobs.

## Progress

Implementation and regression assertions: **4/6 items complete (about 67%)**. Runner-backed validation remains pending; no test pass is claimed.

The test exercises a QueryInterface callback panic after it has populated a non-null output pointer, a panic during compensating Release, a successful `RetryCleanup`, and a second post-success retry. The final assertion proves the already released output is not released twice.

## CI

- Commit: `ff49f4c9828b497979ae03101634e5af63e529dc`.
- Prior Actions runs have repeatedly been cancelled or left pending with zero jobs. Treat this as runner/queue unavailability, not a code failure or a passing test.
- Keep validation pending until a real Windows runner executes the focused test and the required matrix.
