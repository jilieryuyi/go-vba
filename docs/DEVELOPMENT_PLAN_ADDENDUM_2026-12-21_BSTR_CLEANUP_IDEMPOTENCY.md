# 2026-12-21 — BSTR cleanup retry idempotency

## Incremental plan

- [x] Audit `nativeAutomationReleaseBSTRs` and `NativeAutomationBSTRReleaseError.RetryCleanup` ownership semantics.
- [x] Extend the existing multi-output BSTR regression to retry the retained cleanup after it has completed.
- [x] Assert that no `SysFreeString` call is repeated after successful cleanup, including outputs that originally failed and outputs that succeeded on the first pass.
- [x] Keep the regression in `internal/runtime/automation_typelib_native_windows_test.go`; add no test file.
- [ ] Run focused Windows amd64 TypeLib/BSTR tests on an actual runner.
- [ ] Recheck Windows Vet/checkptr, Linux full/race/Vet, and Windows amd64/arm64 cross-compilation when Actions provides jobs.

## Progress

Implementation and regression assertions: **4/6 items complete (about 67%)**. Runner-backed validation remains pending; no test pass is claimed.

The existing scenario injects independent failures for the first and third BSTR outputs while the second succeeds immediately. The new assertions call `RetryCleanup` a second time after the cleanup scope is complete and verify the attempt counts remain unchanged (`first=2`, `second=1`, `third=2`).

## CI

- Commit: `b6c416eda81e2c26e750f0a928be602efd42fa31`.
- Latest known Actions runs have been pending with zero jobs or cancelled. This is runner/queue unavailability, not a code failure or a passing test.
- Keep validation pending until a real Windows runner executes the focused tests and the required matrix.
