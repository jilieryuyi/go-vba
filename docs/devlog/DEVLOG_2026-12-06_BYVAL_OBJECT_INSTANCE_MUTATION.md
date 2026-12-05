# 2026-12-06 — ByVal object instance mutation versus local reference rebinding

## Coverage added

Added `TestByValObjectParameterSharesInstanceMutationsButNotReferenceRebinding` in `internal/interpreter/byval_object_parameter_shared_instance_test.go`.

The test deliberately checks both halves of VBA object ByVal semantics in one scenario:

1. The callee mutates a public member through its ByVal `Object` parameter. Because the parameter contains a reference to the same object instance, the caller observes the member change (41 to 42).
2. The callee then executes `Set value = Nothing`. That changes only the callee's local parameter slot; the caller's `target` must remain an object reference.

This complements the existing replacement-object rebinding test: it is not another identity-only Echo test and does not duplicate the existing UDT/array snapshot coverage.

## Verification

No local Go test execution was available in this pass. The test is committed as regression coverage but must not be described as passing until an actionable CI run executes it.

The CI workflow now captures logs and uploads artifacts, but recent Actions jobs have failed before runner assignment (`steps: []`, `runner_id: 0`); those failures do not establish a test result.

## Next

- Inspect the CI run for this commit and verify whether runners are assigned.
- If execution starts, inspect the test and vet artifacts.
- If CI remains unable to start jobs, continue investigating the repository Actions/runner environment rather than changing interpreter code without a reproduction.
