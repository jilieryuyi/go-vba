# Devlog — Begin nested clone rollback recovery (2026-12-07)

## Implementation

`AutomationOwnedValue.snapshotPinned` now detects an `AutomationCloneError` returned by a nested clone operation and transfers its cleanup scope into the source owner's `pendingCleanup` queue.

This closes a resource-lifetime gap where:
1. An earlier SAFEARRAY element cloned successfully.
2. A later element failed to clone.
3. Rollback Release of the earlier clone also failed.
4. Snapshot returned an error without a transaction/value through which the nested rollback could be retried.

The source owner now retains that rollback scope. For a reference-cell transaction, Begin's existing failure path retains the source owner on the cell, making `Cell.RetryCleanup` the recovery entry point.

## Regression test

`automation_owned_value_snapshot_nested_clone_retry_test.go` now exercises the full Begin path:
- Two-element Variant SAFEARRAY.
- First element clone succeeds.
- Second element clone fails.
- First clone's rollback Release fails once.
- The Begin error preserves the `AutomationCloneError`.
- The cell retains the source owner.
- `RetryCleanup` releases both the source and the previously failed clone.

## CI diagnosis

The latest workflow run is `47763282029`. Both jobs failed within approximately two seconds, but the Actions jobs API reports `runner_id: 0`, an empty runner name, and no steps for either job. This indicates the jobs did not reach a runner/step execution in the available run record; it is not evidence of a Go test assertion failure. The logs/artifacts endpoints remain unavailable, so the repository's test status is still unverified.

Newly added ownership retry tests were normalized with gofmt. No local full-suite or race-detector result is claimed.

## Next

- Restore/diagnose GitHub Actions runner execution and obtain an actual job log.
- Run `go test ./...`, `go test -race ./...`, and `go vet ./...` on Go 1.23.
- Continue auditing nested SAFEARRAY clone rollback and error propagation paths.
