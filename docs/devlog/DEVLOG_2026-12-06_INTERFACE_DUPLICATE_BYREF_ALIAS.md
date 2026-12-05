# Duplicate interface-valued ByRef aliases

## Regression

Added `TestDuplicateInterfaceByRefArgumentsShareReferenceReplacement`.

The same interface-typed caller variable is supplied to two ByRef parameters. The callee replaces the reference through the first parameter, then tests the second parameter against the first and performs another replacement through the second alias.

The caller must observe the final concrete implementation selected through the second alias.

## Runtime review

Inspected `bindProcedureArgumentValue` and `invokeProcedureDeclaration`. Ordinary ByRef arguments retain their resolved `*variable` cell, and each parameter is bound with `frame.BindReference`. This is the intended shared-storage path; the new regression exercises it with interface projection and object-reference replacement rather than scalar values.

No production runtime change is claimed in this pass.

## Verification

- Regression test commit: `5cbd40f0`.
- No local Go test execution was performed; CI verification is pending.
