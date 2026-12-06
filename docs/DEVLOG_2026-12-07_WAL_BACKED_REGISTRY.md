# 2026-12-07 — WAL-backed durable operation registry

## Implementation

Added `WALHostArgumentTransactionOperationRegistry` in
`host_argument_transaction_registry_wal_adapter.go`.

The implementation satisfies the existing
`HostArgumentTransactionOperationRegistry` interface and the optional
`HostArgumentTransactionUnknownAbortResolver` capability.

Its public constructor is
`OpenWALHostArgumentTransactionOperationRegistry(path)`.

The registry:
- replays the WAL during construction;
- persists a Prepared reservation before returning it;
- persists each state transition before publishing it to in-memory readers;
- persists authoritative abort evidence in the same full-record event as
  Unknown -> Aborted;
- refreshes its in-memory view from the journal before each operation, allowing
  separate registry instances in the same process to observe completed writes;
- closes the underlying WAL through an explicit Close method.

## Regression coverage

Added `host_argument_transaction_registry_wal_adapter_test.go` covering:
- Prepared -> CommitDecided -> Committed across close/reopen;
- durable ResultToken recovery;
- idempotent Reserve and fingerprint mismatch;
- Unknown -> Aborted with evidence surviving restart;
- two registry instances observing each other's completed transitions.

## Scope and guarantees

This implementation provides append-and-sync persistence and replay within the
existing process-local WAL locking model. It does NOT provide cross-process
file locking, atomic commit coupling with an external Office/Host write, or
exactly-once publication by itself. Those guarantees require a Host adapter
protocol that atomically records the commit decision with the Host's durable
publication boundary.

## Validation

GitHub Actions continues to create completed/failed jobs with no runner ID,
steps, or downloadable logs. No Go toolchain execution result is available for
this commit yet; do not interpret the infrastructure failure as a passing test
run or as evidence of a source-level test failure.
