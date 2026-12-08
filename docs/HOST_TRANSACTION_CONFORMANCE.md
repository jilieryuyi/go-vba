# Host transaction adapter conformance

This checklist defines the minimum behavioral contract for an adapter that
implements `runtime.HostArgumentTransactionCoordinator` and
`runtime.HostArgumentTransaction`. It is intentionally independent of VBA
syntax and interpreter fixtures: adapters are responsible for satisfying the
contract at the storage boundary.

## Required coordinator behavior

- `Identity` is stable, non-empty, side-effect-free, and safe for concurrent
  calls.
- `Begin` establishes one consistent snapshot for the complete location set.
- A returned transaction owns the snapshot and every resource needed through
  `Close`.
- If `Begin` returns both a transaction and an error, the caller closes the
  partial transaction exactly once and does not call Rollback.
- If `Begin` panics before returning a handle, the adapter cleans up resources
  it acquired internally.

## Required transaction behavior

| Scenario | Required result |
|---|---|
| Read | Reads from the transaction snapshot, not an unrelated live view |
| Stage | Changes only private transaction staging; never publishes early |
| Commit success | Publishes all staged locations atomically |
| Commit conflict | Publishes none; wraps `ErrHostArgumentTransactionConflict` |
| Definite Commit failure | Publishes none |
| Unknown Commit outcome | Wraps `ErrHostArgumentCommitOutcomeUnknown`; callers must not blindly retry |
| Rollback success | Discards all scalar, array, and array-metadata staging |
| Rollback failure/panic | Must not permit Commit; Close remains callable |
| Close failure/panic | Retains ownership and allows a later Close retry |
| Close after terminal operation | Releases resources without changing the established Commit/Rollback outcome |

## Concurrency and native-host constraints

- Independent transactions may execute concurrently. Shared Host state and
  version validation/publication must be synchronized by the adapter.
- Do not hold a global Host lock across VBA execution.
- For thread-affine APIs such as COM STA objects, dispatch every operation,
  including `Close`, to the owning apartment. A Go mutex does not provide
  thread affinity.
- Treat location handles as opaque and valid through successful Close.
- Preserve array value and declaration metadata as one atomic unit when the
  optional `HostArgumentArrayTransaction` capability is implemented.

## Repository contract tests

`internal/runtime/host_argument_transaction_contract_test.go` contains a
small reference coordinator and tests for:
- all-or-nothing publication across multiple locations;
- optimistic conflict detection without partial writes;
- Rollback discarding every staged write.

These tests validate the public contract model. An adapter integration should
run equivalent scenarios against its real storage implementation; passing the
reference tests alone does not certify an external adapter.

## Validation status

The new test file has been committed, but no Go test execution is claimed.
Run at minimum:

```sh
gofmt -w internal/runtime/host_argument_transaction_contract_test.go
go test ./internal/runtime ./internal/interpreter
go test ./...
go test -race ./...
go vet ./...
```

For Windows Automation adapters, additionally run the repository's Windows
native Automation test job on a runner with the required COM environment.
