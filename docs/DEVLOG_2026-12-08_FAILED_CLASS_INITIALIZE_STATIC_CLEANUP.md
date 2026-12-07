# 2026-12-08 — Static-local cleanup after failed class initialization

## Regression coverage

Added `TestFailedClassInitializeReleasesMethodStaticLocals` to
`internal/interpreter/class_instance_cleanup_test.go`.

The test exercises a partially initialized class instance:

1. `Class_Initialize` calls a method that creates and populates a method-level
   `Static held As Object`.
2. Initialization then fails deliberately.
3. Construction must not return or leave the failed instance registered.
4. Disposal must release the Static-local clone while preserving the caller's
   independent source reference.
5. Closing the EvaluationContext releases that caller reference exactly once.

This closes a lifecycle gap between successful instance disposal (including
Static-local retry) and constructor rollback after persistent method storage
has already been allocated.

## Validation

- Test committed; no local Go toolchain execution was available in this session.
- The commit workflow lookup returned no push runs at query time.
- Do not treat this regression as verified until the focused interpreter test,
  `go test ./...`, `go test -race ./...`, and `go vet ./...` execute on
  allocated runners. Windows native Automation tests remain part of the
  repository validation matrix.
