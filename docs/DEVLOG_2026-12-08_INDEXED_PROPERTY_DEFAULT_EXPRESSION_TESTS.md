# Development log — indexed Property Optional default-expression compatibility

Date: 2026-12-08

## Change

Added `internal/interpreter/indexed_property_default_expression_test.go` to exercise the structural comparison used by indexed Property Get/Let/Set accessor validation.

Coverage includes:

- Case-insensitive identifier defaults.
- Equal and different literal defaults.
- Binary-expression operator and operand differences.
- Expression-tree precedence differences.
- Named-call defaults, including case-insensitive names, argument-order differences, and value differences.
- An accessor-level regression proving a Property Let with a structurally different Optional index default is rejected.

The production comparison helper was already present in `internal/interpreter/lvalue.go`; this batch closes the focused regression gap rather than duplicating or changing that implementation.

## Validation

The test file is committed. It has not yet been executed in a functioning Go runner. Do not treat commit creation or a workflow that fails before job steps as a passing test result.

## Commit

- `8f3d22a65ad5e2f0be4c846806137e589021a151` — structural Optional default-expression regressions.


## Additional regression — class indexed Property Set ByRef

Added `TestHostDefaultMemberInvocationForwardsClassIndexedPropertySetByRefReference` in `internal/interpreter/host_member_test.go`. A Host default member receives an indexed class Property Get/Set target as a ByRef argument and writes a replacement object reference through it. The test verifies that the original indexed property is updated by the class Property Set accessor and that the assigned object identity is preserved.

Commit: `36e8ecaaacb5a953c6f841163dd46f88609fe4f6`.

Validation remains pending a functioning Go Actions runner.
