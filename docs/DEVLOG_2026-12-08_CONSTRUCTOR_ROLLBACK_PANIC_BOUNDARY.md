# 2026-12-08 — Constructor rollback panic boundary

## Runtime change

Updated `newClassInstanceDefinition` in
`internal/interpreter/class_runtime.go` so failed-construction cleanup runs
through the same panic-containment boundary used by EvaluationContext teardown:
`invokeContextCleanup`.

Previously, the constructor defer called `instance.finishDispose()` directly.
A panic from a cleanup callback could therefore escape the defer and mask the
original construction failure. It also bypassed the normal error aggregation
used by retryable context cleanup.

The constructor now converts a cleanup panic into a contextual cleanup error
and joins it with the construction error. The instance remains in the
EvaluationContext registry unless every owned resource was successfully
released; a later `EvaluationContext.Close` can retry retained obligations.

## Lifecycle invariants

- A failed `Class_Initialize` does not run `Class_Terminate`.
- Successful cleanup unregisters the failed instance.
- Failed or panicking cleanup does not silently discard the instance.
- The original construction failure remains part of the returned error when
  cleanup reports an additional error.
- Cleanup callbacks are treated consistently at constructor rollback and
  context teardown boundaries.

## Validation

The production change is committed, but no Go test or CI result has been
observed in this session. Required checks:

- `gofmt -w internal/interpreter/class_runtime.go`
- `go test ./internal/interpreter`
- `go test ./...`
- `go test -race ./...`
- `go vet ./...`

A passing result must be observed before treating this change as verified.
