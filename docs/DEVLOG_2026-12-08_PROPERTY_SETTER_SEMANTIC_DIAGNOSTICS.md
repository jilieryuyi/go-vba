# Property setter value-parameter semantic diagnostics

## Change

`semantic.DiagnosePropertySignatures` now validates the final assigned-value parameter of each Property Let/Set accessor.

| Diagnostic | Condition |
|---|---|
| SEM026 | The final value parameter is Optional (including the invalid Optional-value declaration shape) |
| SEM027 | The final value parameter is ParamArray |
| SEM028 | The final value parameter declares a default |
| SEM029 | An array value parameter is declared ByVal |

The semantic layer now reports these invalid accessor signatures during project analysis, before interpreter registration or execution. The existing interpreter-side signature validation remains in place as a runtime boundary.

## Compatibility

A ByRef array value parameter remains valid and is covered by a positive test. Index parameter validation and Get/Let/Set shared-signature checks are unchanged.

## Tests added

- `TestDiagnosePropertySignaturesRejectsInvalidSetterValueParameters`
- `TestDiagnosePropertySignaturesAcceptsByRefArraySetterValue`

## Validation status

Not executed locally. GitHub Actions has recently failed before emitting job steps or usable logs; no passing test result is claimed.

## Commits

- Implementation: `37bf2e6dfc781028263c05d18f26453efdba4074`
- Tests: `7e2bc8324e0cfe2396a0953ce7b6a2c1560362d7`
