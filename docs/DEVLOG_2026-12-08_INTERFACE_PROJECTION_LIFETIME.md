# Development Log — Interface Projection Lifetime

Date: 2026-12-08

## Change

Added `TestInterfaceProjectionKeepsObjectAliveAfterConcreteAliasSetNothing` to `internal/interpreter/class_interface_identity_projection_test.go`.

The regression creates one class instance, stores it in a concrete-class variable, then assigns the same object to an interface-typed variable. It verifies that:

- Clearing the concrete alias does not dispose the class instance.
- The interface variable still compares as non-Nothing.
- The interface projection remains callable after the concrete alias is cleared.
- Clearing the final interface alias disposes the underlying class instance.
- Closing the EvaluationContext after final release remains safe.

The test captures the underlying `*classInstance` identity before releasing its inspection snapshot, so it can assert disposal directly rather than infer lifetime solely from a member-access error.

## Validation

The test was committed but not executed locally. Workflow `47961437380` completed with both Go 1.23 and Windows native Automation jobs failed; the job endpoint returned no steps or downloadable logs. No passing test result is claimed.
