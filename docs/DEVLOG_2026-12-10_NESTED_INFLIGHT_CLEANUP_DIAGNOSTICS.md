# Nested in-flight cleanup diagnostics — 2026-12-10

## Regression coverage

Added `TestVariableNestedObjectCleanupKeepsAllInFlightBatchesVisible` to `internal/interpreter/variable_reentrant_object_cleanup_test.go`.

The test models an outer object Release callback that registers a second cleanup item and synchronously invokes `retryObjectCleanup` again. The nested Release callback queries the owning Environment's cleanup status and requires both detached batches to remain visible (count 2). After the nested retry returns, the outer batch must remain visible (count 1). Once the outer retry completes, the count and variable obligations must both be zero.

This directly exercises the additive in-flight counter introduced in commit `917ba0f`, including nested defer accounting.

## CI observation

Commit `c1d4b474dc851004501cdee5c5e050f200ad8635` triggered run `48366993723`. Both jobs completed as failures with empty `steps` arrays. The job-log endpoint returned BlobNotFound for both job IDs. Since neither job reports a started step and no runner logs are retrievable, this run does not establish a formatting, compilation, or test failure.

The workflow itself runs gofmt, `go test ./...`, `go test -race ./...` (Linux), and `go vet ./...`; Windows runs gofmt, tests, and vet. These commands have not been executed locally in this environment.

## Next

When GitHub Actions job execution/log availability recovers, rerun the workflow and inspect the actual step output before making source changes based on CI status. Continue lifecycle testing with concurrent retry attempts and callback panic/retry interactions.
