# Development log — 2026-12-08: Enum array identity in ByRef binding

## Change

Extended the scalar Enum/Long ByRef identity rule to typed arrays. An Enum array has a Long-compatible element representation, but it is not a plain Long array for ByRef aliasing. The array binding path now checks both directions:

- Enum array to the same Enum declaration: accepted by the existing declaration-identity rule.
- Enum array to a different Enum declaration: rejected.
- Enum array to plain Long array: rejected even though the element runtime kind is Long.
- Plain Long array to Enum array: rejected by the existing expected-Enum identity check.

The check happens before entering the callee. It does not coerce or mutate the caller's array.

## Regression coverage

Added `TestEnumArrayByRefRejectsPlainLongArrayParameter` to `internal/interpreter/enum_type_identity_test.go`. It initializes an Enum array, attempts to pass it to a Long() ByRef parameter in another module, asserts rejection, and verifies that the caller's element remains unchanged.

## Validation

- Reviewed the array parameter binding path and confirmed that element kind validation alone cannot distinguish Enum from Long.
- Go tests have not been run in this environment. GitHub Actions is the remaining validation source; a queued or infrastructure-failed run is not a passing test result.
