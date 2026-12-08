# P10-17 — Class_Terminate panic boundary and regression correction

Date: 2026-12-09

## Lifecycle hardening

Added `invokeClassTerminate` as the single panic boundary for the one-shot `Class_Terminate` callback. Both explicit `ReleaseObject` and context-driven disposal now receive an ordinary error when user VBA or a Host callback panics; callers no longer depend on the outer `EvaluationContext.Close` cleanup guard to contain the panic.

The helper delegates to `invokeDuringContextTeardown`, whose deferred depth decrement still runs during panic unwinding. This preserves the context teardown-depth invariant.

## Regression test correction

The first regression-test draft used a non-existent exported built-in registration method. Replaced that setup with the same undeclared-variable failure pattern already used by the lifecycle tests in this package. Tests now inspect the instance's one-shot `terminationDone` state directly and verify that:
- callback failure is classified as `ErrClassTerminateFailed`, not pending resource cleanup;
- the instance is still disposed and unregistered;
- a later `Close` can complete without retrying the callback;
- a panic is contained and teardown depth returns to zero.

## Commits

- Corrected lifecycle regression tests: `3534029`
- Contain Class_Terminate callback panics: `ec3f4d6`
- Added panic containment test: `83ede05`
- Simplified panic test: `dde833d`

## Verification

GitHub source files were fetched again after updates. The previous Actions run failed, but the connector could not retrieve its job logs (GitHub returned BlobNotFound), so its failure reason remains unknown. No local Go toolchain or working network clone is available in this session; no test pass is claimed. Run `gofmt -w internal/interpreter/class_runtime.go internal/interpreter/class_lifecycle_test.go`, then `go test ./internal/interpreter`, `go test ./...`, `go test -race ./...`, and `go vet ./...`.
