# 2026-12-04 — Nested ByRef array forwarding and handled errors

- Extended the ByRef dynamic-array lifecycle regression so the caller passes the array through `ForwardGrow`, which forwards it to `Grow`. The innermost procedure performs `ReDim Preserve` and writes a new element; caller-visible contents and bounds are checked after the nested return.
- Added `TestStandardProcedureByRefArrayMutationSurvivesHandledError`: the callee resizes the caller's array, completes writes, then indexes beyond the upper bound. The caller handles the error with `On Error Resume Next`, continues mutating the same array, and verifies that prior writes, new bounds, error metadata, and procedure-frame restoration are preserved.
- These are regression tests for reference forwarding and error unwinding; no runtime behavior was changed.
- Nested forwarding test commit: `4bf5142`.
- Handled-error test commit: `49bc54a`.
- Go tests have not been executed locally. GitHub Actions must be checked for runner startup versus actual test execution.
