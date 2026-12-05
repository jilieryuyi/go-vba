# Interface assignment validation — 2026-12-06

## Added regression coverage

Added `TestInterfaceAssignmentRejectsNonImplementingObjectWithoutMutation` in `internal/interpreter/class_interface_assignment_validation_test.go`.

The test registers an interface contract, one implementing class, and one unrelated class. It assigns the implementing instance to an interface-typed variable, attempts to replace it with the unrelated instance, and verifies:

- the invalid assignment returns an error;
- the original interface variable remains readable;
- the original concrete object identity/type is retained after the failed assignment.

This protects an important runtime invariant: interface compatibility must be checked before committing a reference replacement. A failed assignment must not leave the caller's variable partially updated.

## Commits

- `e008ce8f` — add the regression test.
- `3cbca03e` — include the runtime kind assertion import.

## Verification

The change has been committed to `main`. No local Go test execution is claimed. GitHub Actions run `47551503673` failed before either job started: both jobs report `runner_id: 0`, empty runner names, and no steps. This matches the repository's existing runner-allocation failure pattern; it does not establish whether the new test passes or fails. Verification remains pending until a runner executes the workflow.

## Next work

Extend the same validation boundary to interface-valued object properties and ByRef property arguments. The property setter must reject incompatible concrete objects before mutating backing storage, while preserving the existing object identity when the assignment fails.
