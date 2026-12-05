# Development batch — 2026-12-05

## UDT fixed-string field ByRef mismatch

### Change

Extended `TestStandardProcedureByRefFixedStringRejectsMismatchedWidth` in `internal/interpreter/fixed_string_byref_test.go` with a UDT field case:

- Caller field: `record.Name As String * 4`.
- Callee parameter: `ByRef target As String * 5`.
- Expected result: `ErrUnsupportedArgument`.
- The test initializes the field to `keep` and verifies it remains unchanged after the rejected call.

Together with the existing scalar, array-element, and variable-length cases, the negative matrix now checks all three storage shapes used by the fixed-string ByRef support: scalar, array element, and UDT field.

### Commit

- `b58dca6968d2556553fefdbdf513cc74b4ab8fd7`

### Verification

- No local Go test execution was performed.
- CI status must be checked independently; no test is considered passed based on source inspection alone.
