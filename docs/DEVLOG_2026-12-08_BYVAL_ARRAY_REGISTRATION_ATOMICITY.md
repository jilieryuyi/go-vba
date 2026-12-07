# 2026-12-08 — ByVal array rejection preserves module registration atomicity

## Coverage

- Extended the ByVal-array declaration validation regressions with `TestRegisterModuleByValArrayFailureDoesNotReserveModuleOrProcedure`.
- The test first submits a named module containing an illegal ordinary ByVal array parameter and requires `ErrUnsupportedArgument`.
- It then registers corrected source with the same module name and procedure name. Success proves the rejected declaration batch did not reserve either identity in the module/procedure registries.

## Scope

This is a registration-atomicity regression only; it does not change the VBA signature rule introduced in `e7a33852`. ByRef arrays and the final ByVal Variant ParamArray exception remain valid.

## Verification

The test is committed but has not been executed in this environment. Recent Actions jobs fail before runner allocation (`runner_id=0`, no steps), so no compile or test pass is claimed. Run the focused interpreter test, full Go suite, race detector, vet, and Windows Automation matrix when a runner provides actual execution logs.
