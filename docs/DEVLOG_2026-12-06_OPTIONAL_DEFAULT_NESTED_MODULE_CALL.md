# Nested module calls inside Optional defaults — 2026-12-06

## Change

Added `TestStandardProcedureOptionalDefaultRestoresOwnerAfterNestedModuleCall` to `internal/interpreter/standard_procedure_argument_integration_test.go`.

The test creates two standard modules with same-named module variables:

- The declaring module stores `seed = 40`.
- The nested referenced module stores `seed = 2`.
- The caller root scope stores `seed = 7`.

The omitted Optional default evaluates `NestedDefaults.ReadSeed() + seed`. The expected result is 42: the nested call must execute against its own module, then restore the declaring module before the second operand resolves. The caller's root variable must remain 7.

This specifically covers a re-entrant module transition during default-expression evaluation, beyond the prior tests for direct owner-scope lookup and error restoration.

## Verification

- Test commit: `9df0997f0099b2974736d0193af669f15dc58ea1`.
- GitHub Actions has been triggered by the push; its result must be checked before claiming the test passed.
- No local Go test execution is claimed.

## Next

- Extend equivalent coverage to nested class-instance calls and referenced-project procedure calls.
- Audit restoration of module options and execution state across successful, failing, and panicking default evaluation.
- Continue implementing the VBA runtime independently of the existing Go Office kernel; Office integration remains an adapter-layer responsibility.

## CI follow-up

- Actions runs `47541087061`, `47541105539`, and `47541125181` were checked.
- Both `Test (Go 1.23)` and `Windows native Automation (Go 1.23)` report `runner_id=0`, an empty runner name, and no steps.
- The jobs failed before runner allocation. The new Go test did not execute, so neither a pass nor a compiler/assertion failure can be inferred from these runs.
