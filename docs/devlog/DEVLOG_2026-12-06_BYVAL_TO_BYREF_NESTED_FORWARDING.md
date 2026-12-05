# ByVal object forwarded to nested ByRef procedure

## Scope

Add a distinct regression case for a ByVal object parameter whose local reference slot is forwarded to a nested ByRef procedure.

## Expected VBA behavior

- The caller passes an object variable to an outer ByVal parameter.
- The outer procedure receives its own parameter/reference slot, initially pointing to the same object instance as the caller.
- The outer procedure forwards that local parameter to an inner ByRef parameter.
- The inner procedure assigns Nothing to its ByRef parameter. This rebinds the outer procedure's local slot, because that is the storage location supplied to the nested call.
- The caller's original variable remains bound to the object.
- The outer procedure can still access the object through its own local slot only if the nested ByRef assignment did not take effect; in this test it should observe Nothing after the nested call. The test therefore verifies caller isolation, not post-clear object mutation.

## Regression test

`internal/interpreter/byval_object_nested_byref_forwarding_test.go` adds `TestNestedByRefRebindingOfForwardedByValObjectKeepsCallerReference`.

The inner ByRef procedure clears the outer ByVal slot. The caller must still hold the original object and observe its field unchanged at 41.

## Verification

No local Go test execution was available in this GitHub-only workflow. The test is committed but unverified until CI reaches the Go test step.

## Follow-up

Inspect the next Actions run. If runner startup remains unavailable, continue with isolated semantic coverage and avoid claiming passing tests.
