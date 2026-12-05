# Nothing through interface arrays and ByRef — 2026-12-06

## Coverage added

Added `internal/interpreter/interface_nothing_byref_test.go` with interpreter-level cases for:

- Assigning an implemented object to an interface scalar and interface-typed array element.
- Passing the array element ByRef to a procedure that executes `Set target = Nothing`.
- Verifying the caller's array element becomes Nothing while an independent scalar alias still refers to the original object.
- Clearing the scalar interface variable through the same ByRef procedure.
- Directly assigning Nothing to an interface-typed array element and checking `Is Nothing`.

These checks cover both direct Set and ByRef proxy write-back. They also ensure the cleared array slot no longer exposes an object reference.

## Runtime review

Reviewed `runtime.ObjectIs`: Nothing is handled before object-kind validation, and the operator returns true only when both operands are Nothing. The nested identity-provider traversal is therefore not entered for a cleared reference.

Reviewed the array-element l-value proxy: it validates assignment before storing, and its read path retrieves the current slot value. This means a ByRef Set to Nothing should update the original array slot rather than a detached temporary. No runtime implementation change was made in this pass; the tests lock down the existing contract.

## Verification

The latest Actions jobs still fail before runner allocation (runner ID 0 and zero steps). The new tests have not been compiled or executed in CI. Treat them as added regression coverage pending a functioning runner, not as verified passing tests.
