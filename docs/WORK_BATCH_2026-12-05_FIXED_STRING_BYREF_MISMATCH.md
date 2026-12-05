# Development batch — 2026-12-05

## Fixed-width ByRef compatibility rejection

### Change

Added `TestStandardProcedureByRefFixedStringRejectsMismatchedWidth` in `internal/interpreter/fixed_string_byref_test.go`.

The table covers three incompatible caller declarations passed to `ByRef target As String * 5`:

- Scalar `String * 4`.
- Array element `String * 4`.
- Variable-length `String`.

Each case expects `ErrUnsupportedArgument`. This protects caller storage metadata: a ByRef alias must not silently reinterpret a differently declared string as a five-character fixed-width cell.

### Existing implementation path reviewed

The procedure binder already compares the declared fixed width on scalar and array-element ByRef cells before binding the reference. This batch adds negative regression coverage for those checks; it does not change the binder implementation.

### Commit

- `e6260152aebb247019760e2204223d5dcf45052b`

### Verification

- No local Go test execution was performed.
- The new negative cases are unverified until CI runs with usable job steps and logs.
