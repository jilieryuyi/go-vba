# Three-level interface and Variant parameter forwarding

## Scope

Extend the three-frame mixed ByVal/ByRef regression matrix beyond Object-typed parameters to typed interface references and Variant values containing object references.

## Typed interface case

`internal/interpreter/byval_byref_three_level_interface_forwarding_test.go` adds `TestThreeLevelMixedByValByRefInterfaceForwardingKeepsSlotBoundaries`.

Call chain: caller interface variable → outer ByVal interface slot → middle ByRef alias → inner ByVal interface slot. The inner clear must remain local; the middle clear must rebind the outer ByVal slot; the caller retains the original implementation identity.

## Variant-held object case

`internal/interpreter/byval_byref_three_level_variant_object_forwarding_test.go` adds `TestThreeLevelMixedByValByRefVariantObjectForwardingKeepsSlotBoundaries`.

Call chain: caller Variant → outer ByVal Variant slot → middle ByRef alias → inner ByVal Variant slot. The inner call mutates the shared object (30→31) and clears only its own Variant slot. The middle then clears the outer local Variant slot. The caller's Variant still contains the original object.

## Verification

Both regression tests are committed but not executed. CI runner startup/allocation has been unreliable; no local Go test, gofmt, or vet execution has been performed. Do not interpret these tests as passing until the Go test jobs execute.

## Next

Add Variant-held interface view coverage at the same depth, then inspect argument binding/error paths to test frame cleanup on failures. Prioritize obtaining a functioning test runner.

## Variant-held interface view

`internal/interpreter/byval_byref_three_level_variant_interface_forwarding_test.go` adds `TestThreeLevelMixedByValByRefVariantInterfaceForwardingKeepsSlotBoundaries`.

The caller stores a typed interface view in a Variant. The call chain forwards the Variant through outer ByVal, middle ByRef, and inner ByVal frames. The inner clear must remain local; the middle clear must clear the outer local Variant slot; the caller's Variant must remain identical to the typed interface variable and retain the implementation's VBA class identity.

Test commit: `61e1a790`. This test is also committed but not executed.
