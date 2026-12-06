# Development Log: Partial Temporary ByRef Cleanup Retry

Date: 2026-12-06

## Scope

Exercise the ownership boundary when a class member receives multiple host-supplied ByRef arguments whose caller storage is unavailable, so GoVBA creates detached temporary variable cells.

## Change

Added `TestClassInstanceTemporaryArgumentCleanupRetriesOnlyFailedCells` to `internal/interpreter/class_instance_cleanup_test.go`.

The regression injects a failure into the first temporary cell's final object-reference release while allowing the second cell to close successfully. It verifies that:

- cleanup continues after the first failure and releases the second temporary cell;
- only the failed cell is retained in `classInstance.pendingArgumentCells`;
- the failed cell keeps its ownership marker until release succeeds;
- retry releases the retained cell and does not release the already-cleaned cell twice.

## Validation status

The test is committed, but has not been executed in this environment. GitHub Actions history has repeatedly shown runner-allocation failures with no job steps or logs, so those runs do not establish a compiler or test result. Run `gofmt -w internal/interpreter/class_instance_cleanup_test.go`, the focused test, `go test ./...`, `go test -race ./...`, and `go vet ./...` when an actionable Go 1.23 runner is available.

## Next work

Continue the class-instance ownership audit across procedure activation return-value handoff and nested object graphs. Preserve the existing rules: caller-backed ByRef aliases are non-owning, detached temporary ByRef cells are owned by the class instance until cleanup completes, and `Class_Terminate` is one-shot across retries. Office object-model integration remains a later Host Adapter to the user's existing Go Office kernel.
