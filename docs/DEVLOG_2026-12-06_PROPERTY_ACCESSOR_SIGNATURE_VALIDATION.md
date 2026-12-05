# Property accessor signature validation — 2026-12-06

## Runtime and registration validation

Property accessor declarations now use the shared procedure-parameter validator at class registration:

- Property Get signatures are checked for duplicate case-insensitive names, valid ByRef/ByVal modes, Optional ordering/default requirements, and valid terminal ParamArray declarations.
- Property Let/Set signatures are checked through `validatePropertySetterSignature`, including all index parameters and the final assigned-value parameter.
- The setter validator now rejects a final value parameter whose name duplicates an index parameter (case-insensitively). The index-only validation previously could not detect this collision because the final value slot is intentionally excluded from the index signature.

## Regression coverage

- `property_setter_signature_test.go`: rejects duplicate index/value parameter names.
- `class_registration_test.go`: rejects duplicate names in Property Get and across Property Let index/value slots, and checks that invalid class registration does not mutate the registry.

## Commits

- `a7624444` — runtime signature validation.
- `84f5e7df` — setter signature regression test.
- `2fd97328` — class registration regression test.

## Verification

Actions run `47544494940` for the runtime patch completed with both Go 1.23 jobs marked failed, but both jobs expose `steps: null` and `logs_url: null`. No actionable test output is available; this is not evidence that the patch passed or that source code caused the failure. No local Go execution was available. The work remains unverified until a runner provides test logs.
