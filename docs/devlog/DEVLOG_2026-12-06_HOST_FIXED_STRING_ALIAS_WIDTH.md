# Host fixed-length String alias width preflight

Date: 2026-12-06

## Change

Added `TestHostProcedureFixedStringAliasesRequireMatchingWidthBeforeRead` to `internal/interpreter/host_procedure_versioned_array_test.go`.

The regression binds two fixed-length String ByRef parameters with different declared widths to distinct Host wrappers that report the same stable storage identity. It asserts that the invocation rejects the incompatible aliases with `ErrUnsupportedArgument` before either wrapper receives a Read or Write callback.

This extends the Host scalar alias declaration matrix beyond primitive numeric types and distinct Enum declarations. Fixed-length String width is part of the ByRef storage contract; equal Variant kind alone is not sufficient.

## Commits

- Test: `c981d5e1`
- Import fix: `7495f68e`

## Verification

GitHub Actions runs triggered by both commits failed, but the job response exposed no step summaries and no usable logs. The result does not establish whether compilation or tests ran. No successful local Go test execution is available; verification remains pending.
