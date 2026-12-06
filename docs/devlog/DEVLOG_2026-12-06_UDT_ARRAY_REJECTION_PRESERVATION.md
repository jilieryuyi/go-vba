# Preserve existing nested UDT array on rejected assignment

## Test added

Commit `319f05e8` adds `TestUDTArrayFieldAssignmentRejectsForeignNestedIdentityWithoutReplacingExistingArray`.

The test initializes a destination UDT array field with bounds `2 To 2` and a nested value of `314`. It then places a foreign-identity nested UDT array into a source cell through a deliberate host/legacy-boundary injection, and executes a normal whole-array field assignment.

The interpreter must reject the source with `ErrUDTTypeMismatch`. The test verifies that the destination's bounds and nested value are unchanged. This extends the existing unallocated-destination rejection test to cover preservation of pre-existing data.

## Scope and verification

The injected source represents an unsafe host or legacy value that bypassed typed-cell validation; it is not claimed to be a value ordinary VBA code can construct in a correctly typed variable.

No local Go toolchain is available in this session. The test is committed but not execution-verified.

## Next

Check whole-array Property Get assignment and object-bearing UDT array ownership on rejection. Run focused and full interpreter tests when CI runner allocation is available.
