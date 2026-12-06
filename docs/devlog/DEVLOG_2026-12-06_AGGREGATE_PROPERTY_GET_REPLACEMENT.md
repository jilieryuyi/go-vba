# Aggregate Property Get replacement ownership

## Coverage added

- `TestPropertyGetVariantArrayAssignmentReleasesDisplacedObjectOwnership`: replace a local Variant array containing an owned object with a Property Get array result. Verify the displaced object has no remaining owners and the replacement retains source, property, and destination ownership.
- `TestPropertyGetUDTAssignmentReleasesDisplacedNestedObjectOwnership`: replace a local Variant containing a UDT with direct and nested object leaves. Verify both old leaves are released, both new leaves remain readable, and all references balance after context teardown.

## Commits

- `98f0e250` — array replacement regression.
- `3988f935` — UDT replacement regression.
- `fac289b0` — initial array test commit; declaration slice type corrected in `98f0e250`.

## Verification

This batch adds regression coverage and does not alter runtime implementation. No local Go toolchain is available in this execution. CI results must be inspected for runner allocation and actual test steps; a queued run or pre-runner failure is not a passing test.

## Next

Add failure atomicity coverage: when assignment of an aggregate Property Get result fails, the destination's old aggregate and nested object references must remain intact. Then test recovery/retry and run focused/full/race/vet when runners are available.
