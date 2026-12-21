# 2026-12-21 — Multi-result native ByRef decode failure cleanup

## Incremental plan

- [x] Extend the existing Windows/amd64 `automation_dispatch_windows_test.go` regression from one earlier decoded `IDispatch` result to two earlier decoded results followed by a deliberately unsupported third ByRef VARTYPE.
- [x] Verify both earlier decoded ownership obligations remain pending after the third argument fails to decode.
- [x] Inject a transient failure in the second `IUnknown::Release`, after one successful release; verify only the still-owned dispatch remains pending for retry.
- [x] Retry the same resource scope and verify each native dispatch pointer is successfully released exactly once.
- [x] Strengthen the retry case: allow one Release to succeed, fail the next Release, then prove retry does not release the completed pointer twice.
- [ ] Obtain runner-backed Windows/amd64 execution and inspect the test result.
- [ ] Recheck Linux full/race/Vet and Windows Vet/checkptr plus amd64/arm64 cross-compilation on a non-cancelled CI run.

## Progress

Implementation and regression assertions: **5/7 plan items complete (about 71%)**. Validation remains explicitly pending; no Windows test pass is claimed.

The regression is consolidated in the existing `internal/runtime/automation_dispatch_windows_test.go`; no test file was added. The test uses two owned fake COM objects and a third scalar ByRef argument whose VARTYPE is changed to an unsupported value after construction. It asserts both earlier pending dispatch values survive decode failure, then injects a failure on the second Release after the first has succeeded. It verifies the completed release is not repeated, the still-owned dispatch remains pending, and a subsequent `Scope.Close` releases the remaining pointer exactly once.

## CI

- Regression commits: `b28ec48e2bc1bcc5ac34dc8a845b254fe480c041` (multi-result decode failure) , `a2049875940713d2eac37651196947d27853de7e` (partial cleanup retry), and `af0851eb5731909e10970830ab6472fb4cf80fbe` (assertion wording cleanup).
- Push workflow Run #27697 (ID `50819313067`) is **pending** with zero jobs; Run #27696 (ID `50819302655`) and #27695 (ID `50819255006`) were cancelled before runner execution.
- Runs #27693 and #27694 were cancelled before useful validation; earlier runs #27689–#27692 were also cancelled or left without runner-backed results.
- Queue/cancellation state is infrastructure status, not a source failure and not a test pass. Continue development while waiting for runner-backed evidence; do not weaken CI gates or mark validation complete.
