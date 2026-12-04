# 2026-12-04 — Shared Property Let/Set signature validation

## Change

Added `validatePropertySetterSignature` to centralize declaration validation for source-level Property Let/Set assignments and host-facing indexed-property writes.

The helper verifies:
- The declaration is a Property Let or Property Set procedure.
- A final value parameter exists.
- Index parameters follow the shared procedure parameter rules, with ParamArray disallowed.
- The final value parameter is required, non-ParamArray, and explicitly ByRef or ByVal.

Both `assignPropertyWithArguments` and `invokePropertySetter` now use this helper. This closes a validation gap where the host-facing path did not perform the same complete index-parameter and value-parameter mode checks as source-level assignment.

## Regression coverage

Added `internal/interpreter/property_setter_signature_test.go` with valid scalar and Optional Variant index cases, plus invalid Optional ordering, ParamArray, invalid passing mode, Optional value parameter, wrong procedure kind, nil declaration, and missing value parameter cases.

## Commits

- Implementation: `7d9bf411880e5e4899a7a374fb302b00af51a192`
- Tests: `7421ffa09c659d1c7bed306d4a3a11adc9aa5cba`

## Validation status

GitHub Actions run `47347951938` ended in failure, but the job did not expose step details and its log endpoint returned no readable log. This does not establish whether the failure occurred during runner initialization or Go test execution. The changes are therefore not marked as tested or passing.

Next validation: gofmt, targeted interpreter tests, `go test ./...`, and `go vet ./...` in an available Go execution environment.
