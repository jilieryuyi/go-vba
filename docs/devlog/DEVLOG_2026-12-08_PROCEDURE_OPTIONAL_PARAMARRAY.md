# Ordinary procedure Optional + ParamArray binding coverage

- Added `internal/interpreter/procedure_optional_paramarray_integration_test.go`.
- Extends existing class Property Get coverage to ordinary source-level procedure calls.
- Covers positional omission of an Optional default before ParamArray values (`CollectValues(, 20, 30)`) and an empty ParamArray with the Optional default applied.
- Verifies the combined result and procedure-frame restoration.
- Regression tests only; no runtime implementation changed.
- CI status is pending for the current main branch. Earlier Actions runs failed before runner allocation with empty step lists, so those failures do not establish a Go compile/test failure.
