# Aggregate assignment across handled errors

## Tests added

- `TestPropertyGetVariantArrayAssignmentSurvivesSubsequentResumeNextError` (`f3db7e1f`): assigns an array-valued Property Get into a local Variant, raises a later VBA error, handles it with Resume Next, and verifies the destination's nested object remains valid.
- `TestPropertyGetUDTAssignmentSurvivesSubsequentResumeNextError` (`1f86a0a2`): repeats the recovery scenario with a UDT containing direct and nested object leaves.

## Scope

These cases establish that an already completed aggregate assignment remains valid across a subsequent handled VBA error. They do not establish rollback behavior for an error raised during the assignment itself, and they do not change runtime implementation.

## Verification

No local Go toolchain is available in this session. The tests must not be reported as passing until GitHub Actions allocates a runner and executes the relevant steps.

## Next

Find a deterministic, supported VBA-level assignment failure suitable for testing destination rollback. Avoid manufacturing an internal runtime failure that cannot occur through supported language semantics. Then add failure/retry coverage and run focused interpreter tests, the full suite, race detector, formatting, and vet when runner capacity returns.
