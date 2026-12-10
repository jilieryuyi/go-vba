# GoVBA continuation — unclassified operation diagnostic with typed cleanup error

Added `TestMapErrorUnclassifiedPrimaryDiagnosticDoesNotHideTypedRuntimeCleanupError` to `internal/runtime/errors_wrapped_host_test.go`.

This complements the existing unclassified-first-branch / typed-HostError case. It verifies that a generic adapter diagnostic in the first branch does not prevent a later typed VBA RuntimeError from supplying the VBA-facing metadata. The full joined tree must still remain reachable through `errors.Is`, including both the operation diagnostic and the cleanup procedure's cause.

The test uses a wrapped `errors.Join` to exercise traversal through both single-error wrappers and multi-error branches.

## Validation

This is committed regression coverage, not a claimed test pass. GitHub Actions currently reports completed failures without step details or downloadable logs, so source-level validation remains unavailable in this pass. Required checks: focused runtime tests, `go test ./...`, `go test -race ./...`, and Windows Automation tests.

## Next

Keep the precedence matrix explicit: known operation outcomes win; when the operation branch is unclassified, the first typed VBA/Host error supplies metadata; all other branches remain diagnostic causes. Continue checking that this rule is stable across nested join trees.
