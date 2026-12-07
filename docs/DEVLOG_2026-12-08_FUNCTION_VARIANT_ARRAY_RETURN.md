# 2026-12-08 — Variant Function returns containing object references

## Change

Extended `internal/interpreter/function_object_return_ownership_test.go` with `TestFunctionVariantArrayReturnTransfersNestedObjectOwnership`.

The test invokes an interpreted VBA Function declared with a Variant parameter and Variant return type. Its input is a one-dimensional Variant array with a non-zero lower bound and an Automation object in a nested element.

It verifies:

- The returned aggregate preserves its allocation and original lower bound.
- Scalar and object elements remain readable after the procedure Activation has closed.
- The source array and returned array are the only remaining owners after the call.
- Releasing the caller's result and then closing the EvaluationContext balances all object references.

This complements the existing Property Get array/UDT ownership coverage with an ordinary Function return path. No production implementation was changed because the existing return path already clones the complete owned Variant graph before frame cleanup; this commit adds a regression guard for that contract.

## Validation

The test and development note are committed to `main`. A successful CI run has not yet been observed.

Required checks:

- `gofmt -w internal/interpreter/function_object_return_ownership_test.go`
- `go test ./internal/interpreter -run 'TestFunctionVariantArrayReturnTransfersNestedObjectOwnership$'`
- `go test ./...`
- `go test -race ./...`
- `go vet ./...`
