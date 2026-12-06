# Development Log: Environment Cleanup After Independent Release Failures

Date: 2026-12-06

## Scope

Verify that Environment teardown is best-effort across independently owned variable cells and that a retry does not repeat successful COM releases.

## Change

Added `internal/interpreter/environment_close_partial_failure_test.go`.

The regression declares three independently owned object variables in A, B, C order and injects a one-shot Release failure for B. It verifies:

- `Environment.Close` visits cells in reverse declaration order (C, B, A);
- the B failure is returned and remains discoverable with `errors.Is`;
- cleanup continues after B fails, so A and C are still released;
- a second `Close` retries only B;
- successful releases for A and C are not repeated.

This test makes the partial-progress contract explicit at the Environment boundary, complementing the class-instance multi-Environment disposal test.

## Validation status

The test has been committed but has not been executed in a Go runner. Recent GitHub Actions runs have returned failed jobs without actionable step output; that is not evidence that this test passed or failed.

Run when a working Go 1.23 runner is available:

```sh
gofmt -w internal/interpreter/environment_close_partial_failure_test.go
go test ./internal/interpreter -run '^TestEnvironmentCloseContinuesAfterIndependentReleaseFailure$' -count=1
go test ./...
go test -race ./...
go vet ./...
```

## Architectural constraint

GoVBA remains an independent VBA language runtime. Office document-model functionality belongs to the user's existing Go Office kernel and will be connected later through a Host Adapter.
