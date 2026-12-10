# GoVBA continuation — scalar/array transaction staging exclusivity

## Contract audit

The public `HostArgumentArrayTransaction` contract states that one Host ByRef identity has exactly one storage shape per transaction. A location staged through scalar `Stage` must reject `StageArray`, and a location staged through `StageArray` must reject scalar `Stage`.

The Runtime contract-test adapter already enforced the array-then-scalar direction through `Stage`, but its `StageArray` implementation did not reject an identity already present in the scalar staging map. That made the reference adapter internally inconsistent with the documented contract and left the reverse direction untested.

## Change

- Added the missing scalar-map guard to `contractTransaction.StageArray`.
- Added a regression test for scalar Stage followed by rejected StageArray.
- Added the inverse regression test for StageArray followed by rejected scalar Stage.
- Both tests roll back and close after the rejected operation to verify the transaction remains usable for its legal terminal cleanup path.
- Switched the test values to the canonical `Array` Variant constructor.

## Validation

The change is committed to main. It has not been executed in a local Go toolchain in this editing pass. CI must confirm compilation and execution, especially that zero-value `ArrayArgumentMetadata` is valid for the chosen one-element array fixture.

## Next

Audit production Host transaction adapters for the same two-way storage-shape invariant. The contract fixture is not a substitute for verifying adapter implementations.
