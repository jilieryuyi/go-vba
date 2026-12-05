# Development batch — 2026-12-05

## Rejected ByRef calls preserve caller storage

### Change

Strengthened `TestStandardProcedureByRefFixedStringRejectsMismatchedWidth` in `internal/interpreter/fixed_string_byref_test.go`.

Each incompatible call now starts with caller storage containing `keep`, attempts to pass it to `ByRef target As String * 5`, verifies `ErrUnsupportedArgument`, and then reads the original scalar or array element back.

The assertion accepts the declared fixed-width representation (`keep ` for `String * 4`) and the variable-length representation (`keep`). It ensures that a rejected argument binding does not partially overwrite caller storage.

### Commit

- `66981565d91717989b93bed29ce0d756b8c868d6`

### Verification

- No local Go test execution was performed.
- CI must provide a runnable job and usable logs before this regression can be considered verified.
