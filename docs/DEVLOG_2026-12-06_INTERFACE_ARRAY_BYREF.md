# Interface array identity through ByRef — 2026-12-06

## Regression scope

Added `internal/interpreter/interface_array_byref_identity_test.go` to exercise the intersection of three existing runtime contracts rather than testing them in isolation:

1. A concrete class instance is assigned to an array declared with an implemented VBA interface element type.
2. VBA `Is` compares the interface array element against concrete variables by underlying object identity.
3. The array element is passed ByRef to a procedure whose parameter is interface-typed; replacing the reference in the procedure must update the caller's array element, preserve identity, and continue dispatching through the interface contract.

The fixture uses two concrete implementations with distinct dispatch results so the final call verifies that the ByRef write-back changed the actual stored reference, not merely the reported type.

## Runtime review

Reviewed `arrayElementCellFromBase` in `internal/interpreter/lvalue.go`. It builds an l-value proxy carrying the array element's declared object type and project identity. Its write path routes through `variable.assignValue` before storing the element, so the existing Set validation and interface projection are applied at the array boundary. The test now locks this behavior together with ByRef aliasing and `Is`.

No runtime code change was necessary for this path based on the current implementation.

## Commits

- `ae220bc7` — initial interface-array ByRef regression.
- `ca03c40b` — make numeric fixture conversion explicit.
- Latest fixture-helper cleanup commit follows this entry.

## Verification

CI remains unreliable because recent jobs failed before runner allocation (runner ID 0, no steps). The new regression has not been executed by a Go compiler or test runner in this environment. No passing test claim is made.

## Next target

Continue with `Nothing` assignment into typed interface array elements and ByRef parameters, then add host-provided interface views to the same `Is` and array-reference contract.
