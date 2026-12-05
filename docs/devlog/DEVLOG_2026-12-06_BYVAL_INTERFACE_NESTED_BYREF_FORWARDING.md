# ByVal interface view forwarded to nested ByRef

## Scope

Add coverage for a typed interface reference crossing a ByVal frame and then being forwarded ByRef to a nested procedure.

## Contract

- The caller owns an interface variable referencing a class instance.
- The outer ByVal parameter receives an independent local interface-reference slot.
- The nested ByRef procedure aliases that outer local slot and assigns Nothing.
- The outer procedure observes Nothing in its own slot.
- The caller's interface variable remains an object reference to the original implementation.

This complements the Object-typed test: it verifies the same storage boundary when the parameter's declared type is an implemented VBA interface rather than Object.

## Regression test

`internal/interpreter/byval_interface_nested_byref_forwarding_test.go` adds `TestNestedByRefRebindingOfForwardedByValInterfaceKeepsCallerView`.

## Verification

The test is committed but not verified. GitHub Actions currently fails before runner assignment; no local Go test, gofmt, or vet execution was performed.

## Follow-up

Run this test and the full suite once Actions jobs reach their first step. Then extend coverage to interface-view identity and Variant-held interface references if the current behavior or implementation leaves those cases untested.
