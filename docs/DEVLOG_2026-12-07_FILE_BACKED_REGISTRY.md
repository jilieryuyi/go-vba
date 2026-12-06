# 2026-12-07 — File-backed transaction registry

## Implemented

Added `FileHostArgumentTransactionOperationRegistry` in `host_argument_transaction_registry_file.go`.

- Opens or initializes a versioned JSON snapshot using the standard library only.
- Persists complete registry snapshots through a same-directory temporary file, file sync, close, atomic rename, and directory sync on non-Windows platforms.
- Uses owner-only directory creation where possible and 0600 snapshot files.
- Restores all validated operation records on reopen; rejects malformed snapshots, unsupported snapshot versions, unknown fields, trailing values, invalid record invariants, and duplicate `(domain, operation ID)` keys.
- Implements Reserve, Get, CompareAndTransition, and evidence-backed Unknown -> Aborted using the existing in-memory state machine under a per-instance mutex.
- If persistence fails before rename, the in-memory mutation is rolled back. If rename has succeeded but the subsequent directory sync reports an error, the new in-memory state is retained because the durable replacement has crossed its commit point; the caller receives the sync error and must reconcile by reading the registry rather than assuming rollback.

## Explicit limits

This is a single-process, single-instance-per-path file backend. It does not coordinate multiple registry instances or processes opening the same path. It does not provide a multi-file transaction, nor can it atomically couple its snapshot update to an external Office Host publication. Production adapters requiring cross-process writers or atomic Host publication still need a database/WAL-backed coordinator or an equivalent storage primitive.

The Windows implementation syncs the temporary file before replacement; directory syncing is skipped because portable Go directory sync is not available there. Actual Windows runner validation remains pending.

## Tests added

- Reserve + CommitDecided survive close/reopen.
- Unknown -> Aborted stores state and both evidence fields together across reopen.
- Fingerprint reuse remains rejected after restart.
- Malformed, unknown-version, unknown-field, trailing-value, and duplicate-key snapshots are rejected.
- Failed rename rolls back the in-memory mutation.
- Concurrent reservations through one registry instance produce one creator.

No test pass is claimed until the Go test suite executes on an assigned runner or a local Go toolchain.
