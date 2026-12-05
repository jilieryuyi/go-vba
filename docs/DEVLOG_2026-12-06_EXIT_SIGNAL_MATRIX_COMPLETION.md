# 2026-12-06 — Complete procedure exit mismatch matrix

Expanded `TestProcedureExitSignalKindMatrix` to exercise all mismatched combinations of the three procedure-level exit statements:

- `Exit Sub`
- `Exit Function`
- `Exit Property`

The valid combinations remain covered for Sub, Function, Property Get, Property Let, and Property Set. The invalid combinations now verify that each signal is rejected by every incompatible procedure kind, rather than checking only a few representative mismatches.

The test also checks execution-depth and call-stack restoration after each case.

Validation remains pending: the recent Actions jobs have failed before runner allocation (`runner_id=0`, no steps), so this new matrix has not been executed. Do not interpret the commit or workflow dispatch as a passing test run.
