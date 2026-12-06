# 2026-12-07 — WAL append and sync fault injection

## Production seam

Added two unexported, per-instance function seams to `HostArgumentTransactionRegistryWAL`:

- `writeFrame` defaults to writing the complete frame to the journal file.
- `syncFile` defaults to the journal file's `Sync` method.

They are intentionally private and default to the production file operations. Tests in package `govba` can replace them to deterministically exercise uncertain I/O outcomes without changing the exported API or relying on platform-specific devices.

## Regression coverage

Added `host_argument_transaction_registry_wal_fault_injection_test.go`.

- Partial frame write: Append returns the injected error, the handle becomes poisoned, subsequent reads/writes reject the handle, and reopening truncates the incomplete tail while preserving the valid prefix.
- Sync failure: Append returns the injected error and poisons the handle. Reopening replays the complete frame if it is visible in the filesystem; the test documents that a failed Sync makes durability uncertain rather than asserting that the event must be absent.

## Validation status

The latest GitHub Actions runs still fail before runner provisioning (no runner ID, no steps, and no downloadable job logs). The changes are committed but not yet verified by the Go toolchain in CI.
