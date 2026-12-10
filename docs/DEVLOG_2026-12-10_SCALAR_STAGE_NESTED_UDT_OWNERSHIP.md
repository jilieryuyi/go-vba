# Scalar Host Stage nested UDT ownership regression

Date: 2026-12-10

## Coverage added

Added `host_argument_stage_scalar_nested_ownership_test.go`.

The fixture uses a nested UDT containing a direct native object reference and a nested array containing another reference to the same native owner. The scalar Host transaction's synchronous Stage callback inspects both levels.

## Assertions

- The callback sees the same Host object identity through both nested paths.
- The callback snapshot independently retains both object-reference edges.
- Callback-returned errors and callback panics both release the callback-scoped snapshot.
- No phantom pending Stage or clone cleanup queue entries remain when snapshot release succeeds.
- The adapter can close after callback failure.
- The caller-owned source remains independently owned until explicitly closed.
- Final native Retain and Release counts balance.

## Validation

The test is committed but has not been executed in a Go runner. CI results must be inspected for actionable steps and logs; a workflow failure with no allocated runner or no logs is not a test result.

## Next

Extend scalar Stage coverage to nested partial-clone rollback failure and ensure its retry obligation is retained by the adapter. Then execute scalar and array ownership suites, all tests, race detector, and vet.


## Additional partial-clone rollback coverage

Added `TestPublicHostTransactionAdapterStageScalarNestedUDTRetainsPartialCloneRollback`. It forces the second nested object Retain to fail and the first rollback Release to fail. The adapter must retain the pending rollback handle, avoid invoking Host Stage with an incomplete snapshot, block Host Close until retry succeeds, and preserve the caller-owned source for later release. Final Retain/Release counts are asserted balanced. This test is committed but not executed.
