# 2026-12-07 — WAL concurrent readers and close lifecycle

## Changes

Added two regression tests around the append-only transaction registry journal.

### Concurrent reader snapshots

`host_argument_transaction_registry_wal_reader_concurrency_test.go` opens four independent reader handles and runs them while a writer appends 48 records. Every observed snapshot must be a complete prefix with contiguous sequence numbers. The test also checks the final snapshot contains all writes.

This complements the concurrent multi-instance writer test: one exercises writer/writer contention, while this one exercises reader/writer interleaving.

### Closed-handle contract

`host_argument_transaction_registry_wal_lifecycle_test.go` verifies that Close is idempotent and that Append and Entries return `ErrHostArgumentTransactionWALClosed` after closure.

## CI status and limitation

The GitHub Actions runs for the preceding WAL changes are failing before any job steps are created. GitHub reports the jobs as completed with failure, but no runner ID, no step list, and no downloadable job logs. Retrying the failed jobs did not change that condition. This is not evidence of a Go test failure, but it also does not verify the new tests.

The new tests must remain marked unverified until Actions provisions runners and executes the Linux and Windows jobs. Do not infer a passing result from the commit being accepted.

## Next engineering steps

1. Re-establish a functioning CI run and run `gofmt`, `go test ./...`, `go test -race ./...`, and `go vet ./...`.
2. Add fault-injection coverage for partial frame writes and Sync failures, checking that poisoned handles cannot continue and reopen performs deterministic recovery.
3. Define the durable Registry/WAL integration boundary, including replay semantics and atomicity of registry state transitions.
