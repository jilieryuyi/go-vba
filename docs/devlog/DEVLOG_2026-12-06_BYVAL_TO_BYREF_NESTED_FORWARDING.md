# ByVal object forwarded to nested ByRef procedure

## Scope

Add a distinct regression case for a ByVal object parameter whose local reference slot is forwarded to a nested ByRef procedure.

## Expected VBA behavior

- The caller passes an object variable to an outer ByVal parameter.
- The outer procedure receives its own parameter/reference slot, initially pointing to the same object instance as the caller.
- The outer procedure forwards that local parameter to an inner ByRef parameter.
- The inner procedure assigns Nothing to its ByRef parameter. This rebinds the outer procedure's local slot, because that is the storage location supplied to the nested call.
- The caller's original variable remains bound to the object.
- The outer procedure's local slot is rebound to Nothing by the nested ByRef assignment. The caller's separate variable must remain bound to the original object.

## Regression test

`internal/interpreter/byval_object_nested_byref_forwarding_test.go` adds `TestNestedByRefRebindingOfForwardedByValObjectKeepsCallerReference`.

The inner ByRef procedure clears the outer ByVal slot. The inner ByRef procedure first increments the shared object's field and then assigns Nothing to its parameter. The outer procedure records that its local parameter is Nothing after the nested call. The caller must still hold the original object and observe the shared field incremented from 41 to 42. This distinguishes shared object-instance mutation from isolated ByVal reference-slot rebinding.

## Verification

No local Go test execution was available in this GitHub-only workflow. The test is committed but unverified until CI reaches the Go test step.

## Follow-up

Inspect the next Actions run. If runner startup remains unavailable, continue with isolated semantic coverage and avoid claiming passing tests.
