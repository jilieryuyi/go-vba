# Mixed ByRef/ByVal nested dynamic-array semantics — 2026-12-10

## Regression added

Added `internal/interpreter/udt_nested_dynamic_array_mixed_byref_byval_test.go`.

One nested UDT argument is passed twice in the same call: once ByRef and once ByVal. Both contain a nested dynamic Long array. The callee mutates both views:
- ByRef path changes the caller's element from 7 to 17.
- ByVal path changes only the local snapshot from 7 to 107, which is observed inside the procedure.

The test therefore checks both write-through and snapshot isolation in one invocation, rather than relying on separate calls that could miss aliasing interactions.

## Validation

The change is committed but has not been executed locally. Check the corresponding GitHub Actions run and inspect its logs before treating this as verified.

## Runtime boundary

This is VBA argument-binding and UDT value-copy behavior. The Office document kernel remains outside this repository and will be integrated through an adapter to the user's existing Go Office kernel.
