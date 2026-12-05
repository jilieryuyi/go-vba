# ByVal Variant object forwarded to nested ByRef

## Scope

Cover the reference boundary when the caller stores an object reference in a Variant rather than in an Object-typed variable.

## Expected semantics

- The caller's Variant contains an object reference.
- Passing that Variant ByVal creates a separate local Variant storage slot.
- The nested ByRef procedure aliases the outer local slot, mutates the referenced object's public field, then assigns Nothing to the local Variant slot.
- The outer procedure observes Nothing in its local slot.
- The caller's Variant still contains the original object reference and observes the shared object's field mutation.

## Regression test

`internal/interpreter/byval_variant_object_nested_byref_forwarding_test.go` adds `TestNestedByRefRebindingOfForwardedByValVariantObjectKeepsCallerReference`.

The test distinguishes Variant storage isolation from object identity: the caller keeps its reference, while the object field changes from 41 to 42.

## Verification

Committed but not executed. Recent GitHub Actions jobs fail before runner assignment (no steps start); local Go test, gofmt, and vet have not been run.

## Follow-up

Validate alongside Object- and interface-typed forwarding tests. Then cover a Variant containing an interface view and a Variant slot passed through multiple mixed ByVal/ByRef frames.
