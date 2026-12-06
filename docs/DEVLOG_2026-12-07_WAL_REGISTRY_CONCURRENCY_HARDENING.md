# 2026-12-07 — WAL-backed Registry concurrency hardening

## Atomic reservation across instances

The first WAL-backed Registry adapter version refreshed the journal and then appended a reservation, but those two operations were individually protected by the WAL path lock. Two adapter instances could therefore both observe a missing operation before either appended Prepared.

Added a registry-level process-local lock keyed by the absolute journal path. Each adapter operation now holds this shared lock across refresh, validation, append, and in-memory publication. This closes the duplicate-reservation race between Registry instances sharing the same path.

The lock is separate from the WAL's internal path lock, avoiding recursive acquisition while the adapter calls Entries and Append.

## Regression coverage

Added `host_argument_transaction_registry_wal_adapter_concurrency_test.go`.
Two Registry instances race to Reserve the same domain/operation/fingerprint. Exactly one must report `created=true`; the other must observe and return the already-persisted reservation.

Added `host_argument_transaction_registry_wal_adapter_path_test.go` to reject empty and whitespace-only journal paths.

## Guarantee boundary

This synchronization is process-local and applies to instances of this adapter. It does not provide cross-process file locking, and it does not make a Host business write atomic with the registry's commit decision. Those remain responsibilities of a future Host publication adapter protocol.
