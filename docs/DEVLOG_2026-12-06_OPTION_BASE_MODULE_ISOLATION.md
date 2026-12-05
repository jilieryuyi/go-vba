# Option Base isolation across registered modules — 2026-12-06

## Change

Added `TestOptionBaseIsIsolatedAcrossRegisteredModules` to `internal/interpreter/module_array_test.go`.

The test registers two standard modules with different `Option Base` settings (0 and 1), alternates execution of their `ReDim values(3)` statements, and checks each module's lower and upper bounds after every execution. It then evaluates `Array(10, 20)` from the project root and verifies that the root's own base setting remains in effect.

This is an execution-level regression test for module-option isolation and context restoration, beyond the existing semantic analyzer test that only checks the options map.

## Verification

- Test commit: `2e4c3e29668f923e8b57f780a21744955356983d`.
- CI status is recorded in the development status after workflow inspection.
- A failed-job retry of workflow `47542309149` also failed before runner allocation: both jobs still report runner ID 0 and zero steps.
- No local test run is claimed.
