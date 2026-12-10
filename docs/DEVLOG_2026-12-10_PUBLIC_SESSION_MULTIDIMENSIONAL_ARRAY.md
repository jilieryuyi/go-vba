# Public Session multidimensional array ByRef

Date: 2026-12-10

## Regression added

Added `TestExternalSessionByRefMultidimensionalArrayMutationPreservesShape` to `host_array_argument_value_test.go`.

The test invokes a public VBA procedure through `Session.InvokePublicProcedureWithHostArguments` with a rank-two Long array whose bounds are `-1 To 0` and `2 To 3`. VBA mutates all four elements through a `ByRef values() As Long` parameter.

Assertions cover:
- exactly one Host Read and one Host Write;
- rank remains two after write-back;
- both dimensions retain their original inclusive bounds, including the negative lower bound;
- each indexed element retains its independently computed value.

This extends the public Session integration coverage beyond one-dimensional arrays and dynamic-array ReDim allocation.

## Commit

- `f89359af77bcec3e7f09d097d2725e17922c4366` — cover public Session multidimensional array ByRef.

## Validation

The test is committed but has not been executed locally. CI runner allocation failures remain unresolved; no passing test result is claimed.
