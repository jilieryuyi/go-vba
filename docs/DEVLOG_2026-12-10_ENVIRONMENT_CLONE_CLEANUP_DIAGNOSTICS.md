# Environment clone cleanup diagnostics regressions — 2026-12-10

## Changes

Added two regressions to `internal/interpreter/environment_reentrant_clone_cleanup_test.go`:

- `TestEnvironmentCloneCleanupDiagnosticsIncludeDetachedReentrantRetry` verifies that a Host cleanup callback can re-enter Environment diagnostics while the retry queue is detached, and that the retained handle remains visible as one pending, retrying handle. After successful cleanup, all diagnostic counters return to zero.
- `TestEnvironmentCloneCleanupDiagnosticsIncludeOwnedCellOutsideOrder` verifies that Environment diagnostics include an owned Variable cell reachable through the values map even when it is absent from declaration order. The snapshot must not invoke Host cleanup.

These tests exercise the retained-handle sets as the source of truth and protect against diagnostics that accidentally inspect only the mutable retry queues or declaration-order slice.

## Validation

Committed as `7917fce82e82d1f804509d0403eca59fd0087684`.

No local Go test, race test, or gofmt execution is claimed. GitHub Actions did not yet return a workflow run for this push. Validate on Go 1.23:

```sh
gofmt -w internal/interpreter/environment_reentrant_clone_cleanup_test.go
go test ./internal/interpreter -run 'TestEnvironmentCloneCleanupDiagnostics' -count=50
go test -race ./internal/interpreter -run 'Environment.*CloneCleanup|CloneCleanup.*Environment' -count=30
go test ./...
go vet ./...
```

## Next

Continue with ownership integration rather than expanding counters: verify that Environment.Close retries pending handles retained by owned Variable cells discovered through the values map, and that the same handle is not retried twice when it is also present in the Environment-level retained set. Preserve the existing ownership rules; do not treat diagnostic visibility as permission to take ownership or release resources from a non-owning alias.
