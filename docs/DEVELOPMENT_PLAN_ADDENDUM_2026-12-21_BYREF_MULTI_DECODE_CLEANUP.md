# 2026-12-21 — Multi-result native ByRef decode failure cleanup

## Incremental plan

- [x] Extend the existing Windows/amd64 `automation_dispatch_windows_test.go` regression from one earlier decoded `IDispatch` result to two earlier decoded results followed by a deliberately unsupported third ByRef VARTYPE.
- [x] Verify both earlier decoded ownership obligations remain pending after the third argument fails to decode.
- [x] Inject a transient failure in the first `IUnknown::Release`; verify the failed cleanup retains both decoded dispatch values for retry.
- [x] Retry the same resource scope and verify each native dispatch pointer is successfully released exactly once.
- [ ] Obtain runner-backed Windows/amd64 execution and inspect the test result.
- [ ] Recheck Linux full/race/Vet and Windows Vet/checkptr plus amd64/arm64 cross-compilation on a non-cancelled CI run.

## Progress

Implementation and regression assertions: **4/6 plan items complete (about 67%)**. Validation remains explicitly pending; no Windows test pass is claimed.

The regression is consolidated in the existing `internal/runtime/automation_dispatch_windows_test.go`; no test file was added. The test uses two owned fake COM objects and a third scalar ByRef argument whose VARTYPE is changed to an unsupported value after construction. It asserts both earlier pending dispatch values survive decode failure and the first cleanup failure, then verifies a subsequent `Scope.Close` successfully releases both pointers.

## CI

- Commit: `b28ec48e2bc1bcc5ac34dc8a845b254fe480c041`.
- Push workflow Run #27693 (ID `50819111268`) is **queued** with no result yet.
- Earlier Run #27692 (ID `50818433318`) remains **pending** with zero jobs; preceding runs #27689–#27691 were cancelled before useful validation.
- Queue/cancellation state is infrastructure status, not a source failure and not a test pass. Continue development while waiting for runner-backed evidence; do not weaken CI gates or mark validation complete.
