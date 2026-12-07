# 2026-12-08 — Procedure activation cleanup batch isolation

## Change

Added a regression for context teardown when more than one procedure activation is awaiting cleanup and one activation's object Release panics.

The test places two owned activation environments in the pending cleanup queue. The first environment's Release callback panics once; the second environment's Release callback succeeds. It verifies that:

- The panic is converted to a cleanup error rather than aborting the detached cleanup batch.
- Later activations in the same batch are still visited.
- Successfully closed activations are not re-queued or released twice.
- Only the activation whose cleanup failed remains pending.
- A subsequent context Close retries that activation and completes teardown.

This protects the batch semantics implemented by `drainContextCleanupBatch` and the retry ordering used by `EvaluationContext.Close`.

## Validation

The regression and its documentation are committed to `main`. The GitHub editing session does not provide a local Go toolchain, so formatting, compilation, and test execution have not been verified here. Do not interpret the commit as a passing test result.

Required checks:

- `gofmt -w internal/interpreter/procedure_frame_cleanup_batch_test.go`
- `go test ./internal/interpreter -run TestContextCloseContinuesAfterOnePendingActivationCleanupPanics`
- `go test ./...`
- `go test -race ./...`
- `go vet ./...`
