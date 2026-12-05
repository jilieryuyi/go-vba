# ByVal Variant containing an interface view

## Scope

Cover the case where a caller first stores an implemented VBA interface view in a Variant, then passes that Variant ByVal and forwards the local parameter ByRef.

## Expected semantics

- A typed interface variable references a class instance implementing the interface.
- `Set payload = view` stores that interface view in a Variant.
- The outer procedure receives an independent Variant slot through ByVal.
- The inner ByRef procedure assigns Nothing to that local Variant slot.
- The outer slot becomes Nothing; the caller's Variant remains identical to the typed interface variable and retains the original implementation identity.

## Regression test

`internal/interpreter/byval_variant_interface_nested_byref_forwarding_test.go` adds `TestNestedByRefRebindingOfForwardedByValVariantInterfaceKeepsCallerView`.

The test checks both `payload Is view` and the retained concrete VBA class name after the nested call.

## Verification

Committed but not executed. GitHub Actions jobs continue to fail before runner assignment; no local Go test, gofmt, or vet execution has been performed.

## Follow-up

Validate together with the Object-, interface-, and Variant-object forwarding cases. Then test interface-view preservation through multiple nested mixed-mode calls and object-valued Property Get results.
