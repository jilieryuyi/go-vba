# 2026-12-08 — Retry failed Class_Initialize rollback during context teardown

## Regression coverage

Added `TestFailedClassInitializeCleanupFailureIsRetriedByContextClose` to
`internal/interpreter/class_instance_cleanup_test.go`.

The test creates a class whose `Class_Initialize`:

1. Calls a method that stores a host object in a method-level
   `Static held As Object`.
2. Fails after the Static storage has acquired its own object reference.
3. Triggers a one-shot failure in the rollback's COM Release.

The regression asserts that:

- The failed construction returns an error.
- The partially constructed instance remains in the context registry while
  its Static environment still owns a reference.
- The failed instance is not marked initialized and never enters the
  `Class_Terminate` lifecycle.
- `EvaluationContext.Close` retries the retained cleanup obligation.
- Successful retry removes the instance and releases both the Static-local
  reference and the caller's independent source reference exactly once.

This specifically covers the handoff from constructor rollback to context
teardown. A failed cleanup must remain reachable; it must not be mistaken for
a completed disposal.

## Validation status

The test and this development note are committed to `main`. No local Go test
execution was available in this session. A passing CI result has not yet been
observed.

Required checks:

- `gofmt -w internal/interpreter/class_instance_cleanup_test.go`
- `go test ./internal/interpreter -run 'TestFailedClassInitialize(CleanupFailureIsRetriedByContextClose|ReleasesMethodStaticLocals)$'`
- `go test ./...`
- `go test -race ./...`
- `go vet ./...`

Do not mark this change verified until those commands complete on allocated
runners.
