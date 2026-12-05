# Nested UDT multidimensional array field ByRef aliases

## Coverage

Added `TestDuplicateNestedUDTMultidimensionalArrayFieldByRefAliasesSurviveForwarding`.

The regression uses a two-dimensional UDT array with non-zero and negative lower bounds. It passes the same nested field expression (`records(1, 0).Payload.Value`) twice as ByRef arguments, forwards both aliases through a second procedure, and verifies that writes through either parameter are visible through the other and persist in the original array storage.

This extends the existing one-dimensional nested-array alias regression. It specifically exercises the complete l-value path across multidimensional subscript resolution, nested UDT field proxies, and forwarded ByRef parameters.

## Runtime changes

No production change is made in this batch. The purpose is to extend semantic regression coverage before changing storage-proxy behavior without a demonstrated failing case.

## Verification

- Added test: `internal/interpreter/udt_array_multidimensional_nested_field_duplicate_byref_alias_test.go`.
- Local Go tests were not executed in this environment.
- CI must be inspected for runner allocation; previous runs for this branch failed with zero steps and `runner_id=0`, which is infrastructure failure evidence rather than a test result.
