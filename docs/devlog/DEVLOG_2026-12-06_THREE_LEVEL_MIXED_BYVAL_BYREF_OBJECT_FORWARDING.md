# Three-level mixed ByVal/ByRef object forwarding

## Scope

Add a three-frame parameter-storage regression that combines ByVal and ByRef object parameters rather than testing only two-frame forwarding.

## Call chain

`caller -> OuterByValForward(ByVal) -> MiddleByRefForward(ByRef) -> InnerByValMutateAndClear(ByVal)`

- The innermost ByVal frame mutates the shared object and clears only its own reference slot.
- The middle ByRef frame must still see the object after the inner call, proving that the inner ByVal clear did not escape.
- The middle ByRef frame then clears its aliased slot, which is the outer ByVal parameter slot.
- The outer frame sees Nothing, while the caller's reference remains intact.

## Regression test

`internal/interpreter/byval_byref_three_level_object_forwarding_test.go` adds `TestThreeLevelMixedByValByRefObjectForwardingKeepsSlotBoundaries`.

Assertions cover inner ByVal isolation, outer ByVal slot rebinding, shared object mutation (20→21), caller reference preservation, and execution/call stack restoration.

## Verification

Committed but not executed. CI runner allocation failures continue to prevent meaningful test results; no local Go test, gofmt, or vet execution has been performed.
