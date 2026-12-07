# Property Let/Set caller Resume Next and ByRef visibility

Date: 2026-12-07

## Coverage

Added `internal/interpreter/property_let_set_resume_next_byref_integration_test.go` (commit `057b29dc`).

One caller procedure executes both a failing indexed Property Let and a failing indexed Property Set under `On Error Resume Next`. Each accessor performs observable ByRef mutations before raising its own Err:

- Property Let increments the index and updates the caller's value argument.
- Property Set increments the index and replaces the caller's object argument with Nothing.

The test checks that both accessor errors are handled by the caller, subsequent caller statements execute, completed ByRef writes remain visible (no false rollback), Err metadata identifies the final Property Set failure, and procedure/handler state is restored.

This complements the existing indexed Property Get Resume Next and named-handler tests by covering both setter kinds in one caller activation.

## Verification

No local `gofmt` or Go test result is claimed. GitHub Actions runner allocation has been failing before job steps; a runner-backed result is required.
