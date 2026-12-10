# Public Session multidimensional ReDim Preserve

Date: 2026-12-10

## Regression added

Added `TestExternalSessionByRefMultidimensionalReDimPreserveExtendsLastDimension` to `host_array_argument_value_test.go`.

The test invokes a public VBA procedure through `Session.InvokePublicProcedureWithHostArguments`. The Host supplies a versioned rank-two Long array with bounds `-1 To 0, 2 To 2`. VBA executes:

```vb
ReDim Preserve values(-1 To 0, 2 To 3)
values(-1, 3) = 56
values(0, 3) = 78
```

Assertions cover:
- one atomic value/metadata snapshot and one versioned commit;
- version advancement from `v1` to `v2`;
- preservation of the first dimension and extension of only the final dimension;
- identical rank and bounds in the committed array and Host metadata;
- preservation of both original cells and correct values in newly appended cells.

This closes a gap between the previously covered public rank-two ByRef mutation and internal multidimensional Preserve coverage.

## Commit

- `b85a9ef04b13bee7e14c35fb19e5106cd49bda96` — public Session multidimensional Preserve regression.

## Validation

The regression is committed but has not been run locally. CI runner allocation failures are checked separately; no passing test result is claimed.
