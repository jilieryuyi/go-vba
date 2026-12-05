# ParamArray nested-value isolation and host identity

Added `TestParamArrayClonesNestedArrayStorageAndPreservesObjectIdentity`.

The test verifies the two distinct parts of the runtime copy contract when constructing a ParamArray:

- Language-owned nested array storage is cloned. Mutating a nested array obtained from the packed ParamArray does not mutate the source array.
- Host object references retain identity. Copying the ParamArray container does not duplicate or replace the host object.

Also added `TestParamArrayUsesZeroLowerBoundForEmptyAndNonEmptyValues` to pin the zero-based bound contract, including the empty-array upper bound.

This is a focused runtime regression addition; it does not claim full VBA ParamArray compatibility. The GitHub Actions result must be checked independently before treating the tests as executed.
