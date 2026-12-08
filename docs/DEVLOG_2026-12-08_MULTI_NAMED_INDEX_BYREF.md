# Development log — reordered named multi-index Host ByRef aliases

Date: 2026-12-08

## Change

Added an end-to-end external Automation regression in `internal/interpreter/host_member_test.go` for a Host indexed property with two index parameters.

The test calls the same logical indexed property twice using reordered named arguments:

`host.Cell(column:=3, row:=2)` and `host.Cell(row:=2, column:=3)`

Both property results are passed ByRef to one Host method. The Host verifies that the two references expose the same `DispatchReferenceIdentity`, writes through one alias, reads the updated value through the other, then writes again through the second alias. The test checks that Property Put persists the final value and that both index slots reach the adapter.

This moves the earlier pure identity-key test into the parser/interpreter/Automation dispatch path and verifies named-argument normalization does not split one logical indexed storage location.

## Validation

The test change is committed. No successful Go test run has been observed yet. CI must allocate a runner and execute the Go 1.23 suite before this regression is marked validated.

## Commit

- `d0639c37b8b60e2b8c7a0af3554b2e90550241ef` — reordered named multi-index Host ByRef alias regression.
