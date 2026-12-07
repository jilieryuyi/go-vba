# 2026-12-08 — Nested Function object-return ownership

## Change

Added `TestNestedFunctionObjectReturnTransfersOwnershipAcrossEachFrame` to the existing object-return ownership suite.

The regression composes two interpreted VBA Functions:

- `EchoObject(ByVal value As Object) As Object` returns its parameter.
- `ForwardObject(ByVal value As Object) As Object` assigns the nested call result to its own Function result slot and returns that value.

The test verifies the final caller receives a valid object after both activation frames and the inner call temporary have completed cleanup. It checks that exactly the source variable and final caller result remain live, then releases both and asserts AddRef/Release balance after context teardown.

This extends the existing single-frame Function return test to cover ownership transfer across nested activation boundaries without changing the established clone-before-frame-close implementation.

## Validation

Committed to `main`. Test execution, formatting, race checks, and vet remain subject to GitHub Actions; do not treat the commit itself as a passing test result.

Required checks:

- `gofmt -w internal/interpreter/function_object_return_ownership_test.go`
- `go test ./internal/interpreter -run 'Test(NestedFunctionObjectReturnTransfersOwnershipAcrossEachFrame|FunctionObjectReturnTransfersIndependentOwnershipBeforeFrameClose)$'`
- `go test ./...`
- `go test -race ./...`
- `go vet ./...`
