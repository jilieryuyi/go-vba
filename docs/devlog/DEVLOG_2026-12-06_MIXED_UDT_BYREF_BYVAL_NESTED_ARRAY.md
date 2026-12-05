# Mixed ByRef and ByVal nested UDT array forwarding

## Coverage

Added `internal/interpreter/udt_nested_array_mixed_byref_byval_forwarding_test.go` with two focused regressions:

- `TestMixedByRefAndByValNestedUDTArrayForwardingAcrossFrames`: the same ContainerRecord (containing a dynamic array of LeafRecord) is passed as ByRef and ByVal, then both parameters are forwarded to another procedure. The caller must observe the ByRef scalar and nested-array mutations, but not the ByVal mutations.
- `TestByValNestedUDTArrayParameterDoesNotShareNestedArrayStorage`: mutating an element of a nested UDT array through a ByVal UDT parameter must leave caller storage unchanged.

Both tests assert procedure-frame restoration after execution.

## Runtime changes

No production change is made. Existing typed UDT deep-copy and argument-forwarding behavior is now tested in a combined case that crosses nested arrays and multiple procedure frames.

## Verification

- Local Go tests were not executed in this environment.
- Latest known Actions run for the previous head failed before any job steps were emitted. The new test commit has not yet been verified by a runner.
- Next verification: run the focused interpreter tests and full Go 1.23 matrix; inspect any allocated runner logs before making runtime changes.
