# 2026-12-07 — WAL tail recovery and write-loop fault coverage

## Changes

Added `host_argument_transaction_registry_wal_tail_recovery_test.go`.

The table-driven recovery test starts with one durable valid event, then appends an incomplete frame in each of the three framing regions:

- a partial length header;
- a complete length header with a truncated payload;
- a complete payload with a truncated checksum.

For each case, reopening the journal must retain the valid prefix, return exactly the original record, and truncate the file to the original valid-prefix length.

Added `host_argument_transaction_registry_wal_write_all_test.go`.

The tests exercise the low-level write loop with:
- a writer that accepts only a few bytes per call;
- a writer that makes zero progress;
- a writer that returns an underlying injected error.

These tests protect the behavior used when emitting a WAL frame.

## Validation

The repository's latest GitHub Actions attempts continue to fail before any runner steps are created. The jobs report completed/failure with no runner ID, no step list, and no downloadable logs. This infrastructure state does not establish whether Go tests pass or fail.

The new tests have been committed but remain unverified until a runner executes formatting, tests, race detection, and vet.

## Follow-up

Next, add deterministic failure-injection around the WAL append boundary itself (write failure and Sync failure), then verify the poisoned-handle and reopen/replay contract. Keep cross-process coordination explicitly unsupported unless a portable OS-level locking design is introduced.
