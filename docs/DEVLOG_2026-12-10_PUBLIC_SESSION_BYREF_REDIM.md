# Public Session ByRef ReDim write-back

Date: 2026-12-10

## Regression added

Added `TestExternalSessionByRefUnallocatedArrayReDimWritesBackAllocation` to `host_array_argument_value_test.go`.

The test starts with an unallocated dynamic Host array whose declared element default is Long. A public VBA procedure receives it as `ByRef values() As Long`, allocates it with `ReDim values(2 To 3)`, and assigns both elements.

The exported Session invocation verifies:
- one Host Read and one Host Write;
- the array transitions from unallocated to allocated;
- the non-zero inclusive lower bound and upper bound are preserved;
- both element values survive write-back.

This adds a public integration case for dynamic-array allocation, complementing the prior allocated-array mutation case.

## Commit

- `69a426be59d0d63558ac71139fca85e4174aa101` — cover public Session ByRef ReDim write-back.

## Validation

The regression is committed but has not been executed locally. CI runner allocation failures remain unresolved; no passing test result is claimed.
