# 2026-12-08 — Automatic Err clearing on On Error statements

## Compatibility rule

Microsoft's VBA documentation states that Err.Clear is invoked automatically whenever an On Error statement executes. This applies to the handler forms, including GoTo label, Resume Next, and GoTo 0.

Reference: https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/clear-method-visual-basic-for-applications

## Regression coverage

Added `TestOnErrorStatementsAutomaticallyClearErrProperties` in `internal/interpreter/err_object_test.go`.

The test seeds Err.Number, Description, Source, and Erl, executes each On Error form, then asserts those public properties are reset. This pins the runtime behavior already implemented in `context.go`; it does not change production behavior.

## Verification

Code commit: `fd97988f`. Committed; test execution and gofmt verification are pending. CI logs for recent runs are unavailable through the GitHub job-log endpoint, so no pass is claimed.
