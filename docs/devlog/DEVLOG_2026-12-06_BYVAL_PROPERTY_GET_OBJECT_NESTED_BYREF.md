# Object-valued Property Get passed through ByVal and nested ByRef

## Scope

Verify that an object returned by a Property Get can be passed as a ByVal procedure argument without exposing the property's backing reference slot to a nested ByRef rebinding.

## Expected semantics

- A holder's `Child` Property Get returns its stored child object.
- The caller passes `owner.Child` to an outer Object-typed ByVal parameter.
- An inner ByRef procedure mutates the shared child instance and then assigns Nothing to the outer local parameter slot.
- The outer procedure observes Nothing, but `owner.Child` and the caller's `source` variable still reference the original child.
- The shared child mutation remains visible through the Property Get.

## Regression test

`internal/interpreter/byval_property_get_object_nested_byref_test.go` adds `TestPropertyGetObjectPassedByValThenClearedByNestedByRefKeepsPropertyReference`.

The test expects the child's Value to change from 12 to 13 while both caller-side references remain intact. It also checks that interpreter execution/call stacks are restored.

## Verification

Committed but not executed. CI has been failing before runner assignment, and no local Go test, gofmt, or vet execution has been performed.

## Follow-up

Run this with the Object, interface, Variant-object, and Variant-interface forwarding tests. Then consider direct ByRef Property Get arguments only after checking VBA's assignability and temporary/write-back rules for that expression category.
