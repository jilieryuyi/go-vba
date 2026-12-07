# 2026-12-08 — Function return partial-clone recovery

## Change

Added `TestFunctionReturnPartialCloneReleaseFailureIsRetriedByContextClose` to the Function object-return ownership regression suite.

The test exercises the actual interpreted Function return path, not only the runtime clone helper:

1. A Variant array with two Automation object leaves is stored in the caller environment.
2. A Function receives the array ByVal and assigns it to its Variant result cell.
3. The final caller-return snapshot successfully clones the first object, then the second object's AddRef fails.
4. Rollback Release for the first partially acquired return reference fails once.
5. The invocation reports the original AddRef failure while the exact failed rollback obligation remains registered with the EvaluationContext.
6. `EvaluationContext.Close` retries that obligation and completes teardown without repeating successful frame cleanup.

The regression checks clone-attempt boundaries, pending cleanup registration, retry count, and the final closed context state. It protects the ownership boundary where a Function return cannot be produced because the last AddRef transaction failed partway through.

## Validation

The change is committed to `main`. GitHub Actions currently fails before runner allocation (runner ID 0, zero job steps); this is infrastructure failure evidence, not a test result. No passing Go test run is claimed.

Required checks:

- `gofmt -w internal/interpreter/function_object_return_ownership_test.go`
- `go test ./internal/interpreter -run 'TestFunctionReturnPartialCloneReleaseFailureIsRetriedByContextClose$'`
- `go test ./...`
- `go test -race ./...`
- `go vet ./...`
