# Development Log — Native IDispatch puArgErr ABI Mapping

Date: 2026-12-08

## Change

Added a Windows/amd64 integration test in `internal/runtime/automation_invoke_windows_test.go` that drives `InvokeNativeAutomationDispatch` through the native syscall seam.

The fixture:
- Builds source-order arguments containing positional, named, positional values.
- Uses the production `BuildAutomationDispatchParameters` path.
- Inspects the actual native `DISPPARAMS` pointer passed as the Invoke argument, including `cArgs`, `cNamedArgs`, named DISPID, native VARIANTARG VARTYPEs, and rgvarg values.
- Returns `DISP_E_TYPEMISMATCH` and `puArgErr = 1`.
- Verifies the resulting `AutomationExceptionError` resolves raw index 1 to the second positional argument, and that the formatted diagnostic preserves the raw index and correct parameter name.

## Why

The platform-neutral test covered argument reordering and metadata resolution separately. This test crosses the native Invoke boundary and checks that the exact ABI payload is the one used to interpret `puArgErr`.

## Validation

The Windows-only test is committed but not executed in this environment. No gofmt, Windows test, full suite, race, or vet pass is claimed. Check GitHub Actions for a runnable Windows/amd64 result.
