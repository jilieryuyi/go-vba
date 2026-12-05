# Implements property signature validation — 2026-12-06

## Coverage added

Extended `internal/interpreter/class_registration_test.go` with a table-driven registration test:

`TestRegisterClassModuleRejectsIncompatibleImplementsPropertySignatures`

It rejects mismatches in:
- Property Get return type.
- Indexed Property Get index parameter type.
- Property Let assigned-value parameter type.
- Indexed Property Let assigned-value parameter type.
- Property Set object assigned-value type.

Every negative case verifies that the invalid implementation class is not published in the class registry.

Added positive control:

`TestRegisterClassModuleAcceptsImplementsPropertySignatureWithRenamedParameters`

The interface declares indexed Property Get/Let parameters as `index` and `value`; the Private implementation uses `slot`, `position`, and `replacement`. Matching types and binding metadata are accepted despite renamed implementation parameters.

## Runtime assessment

The current implementation uses `sameProcedureSignature` for each required Implements accessor. That comparison checks accessor kind, return type, parameter count, passing mode, Optional/ParamArray metadata, array shape/bounds, default expressions, and parameter types while intentionally ignoring parameter names. This batch locks down the property-specific type cases with regression tests; it does not change runtime code.

## Commit

- Tests: `3d781ae9`, `b94d7fd5`.

## Verification

CI run `47550516404` failed, but both jobs returned no step list and no logs URL. Failed jobs were re-run. No local Go test execution is claimed; verification remains pending.

## Next

Continue with indexed Property Set signature tests and multi-interface property-name isolation. Then exercise object-valued interface property assignments and interface-view conversion under ByRef/ByVal calls.
