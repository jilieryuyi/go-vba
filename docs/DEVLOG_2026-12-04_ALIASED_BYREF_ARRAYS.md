# 2026-12-04 — Aliased ByRef array parameters

- Added `TestStandardProcedureMultipleByRefParametersAliasSameArray`.
- The same caller dynamic array is supplied to two ByRef parameters. The procedure mutates the first element through each parameter, executes `ReDim Preserve` through the first alias, and writes the newly allocated element through the second alias.
- Assertions verify that both aliases observe one storage cell: the caller sees the combined element mutation, the preserved/new element, and the updated upper bound.
- This is a regression test for alias identity and shared dynamic-array lifecycle operations; no runtime implementation was changed.
- Test commit: `2f814ca`.
- Go tests have not been run locally. CI status is tracked separately from source-level test coverage.
