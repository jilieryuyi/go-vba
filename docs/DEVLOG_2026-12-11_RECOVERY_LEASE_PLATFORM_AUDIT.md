# Recovery Lease platform audit — corrected 2026-12-11

## Audit correction

The earlier version of this audit incorrectly described Windows as still using the `!linux` pathname fallbacks for gate, marker, and epoch operations. That description was stale: dedicated Windows implementations are present on the current `main` branch. This correction is based on the actual build-tagged source files, not on the older status notes.

## Current implementation

### Linux

Linux pins a verified directory descriptor per operation and resolves gate, marker, and fencing-epoch entries relative to it:

- `host_argument_transaction_mutation_batch_recovery_gate_root_linux.go`: `openat` with `O_NOFOLLOW`, followed by `fstat` regular-file validation.
- `host_argument_transaction_mutation_batch_recovery_gate_identity_linux.go`: reopens the gate relative to the verified root and compares the inode.
- `host_argument_transaction_recovery_lease_marker_root_linux.go`: marker read and unlink through descriptor-relative operations.
- `host_argument_transaction_recovery_lease_marker_publish_linux.go`: private temp creation and no-replace link publication through the same directory descriptor.
- `host_argument_transaction_mutation_batch_recovery_epoch_read_linux.go` and `...epoch_write_linux.go`: epoch read, temp creation, rename, and cleanup relative to the verified directory.

### Windows

Dedicated Windows implementations are present and use the NT handle-relative primitives in `host_argument_transaction_store_directory_windows.go`:

- `host_argument_transaction_mutation_batch_recovery_gate_open_windows.go`: opens/creates the gate relative to a verified directory handle using `NtCreateFile`; rejects directories and reparse points. Gate identity validation reopens the child relative to the verified root and compares file identity.
- `host_argument_transaction_mutation_batch_recovery_gate_windows.go`: uses `LockFileEx` for the cross-process gate lock.
- `host_argument_transaction_recovery_lease_marker_root_windows.go`: reads and removes marker entries through child handles opened relative to the verified directory.
- `host_argument_transaction_recovery_lease_marker_publish_windows.go`: creates and publishes marker entries relative to a verified directory handle using the shared NT publication protocol.
- `host_argument_transaction_mutation_batch_recovery_epoch_read_windows.go`: reads epoch entries relative to a verified directory handle.
- `host_argument_transaction_mutation_batch_recovery_epoch_write_windows.go`: creates the epoch temp relative to a verified directory handle and publishes by NT handle-relative rename; failed publication cleanup unlinks through the temp handle.
- `host_argument_transaction_recovery_temp_cleanup_windows.go`: enumerates through a pinned directory handle and opens/unlinks matching orphan temps relative to it.

The previous audit's claim that Windows Recovery Lease marker and epoch operations still use pathname fallbacks is therefore incorrect.

## Remaining design boundary

The current public helper signatures accept `root string` plus an expected `os.FileInfo`. Each operation opens and validates its own directory handle, then performs that operation's child namespace work relative to the handle. This protects an in-flight operation from pathname redirection after the directory handle is opened, and a replacement detected before a later operation fails closed.

This is not the same as retaining one directory handle for the entire store/lease lifetime. The store and lease structs retain the canonical path and root identity, not a persistent native directory handle. Consequences to assess before changing the API:

1. A root rename/replacement between separate phases should fail closed at the next open, rather than redirecting that phase into the replacement directory.
2. A lease Release after the configured root path has been renamed may be unable to reopen the original directory by its old path. This can leave cleanup pending until the path is restored; do not silently redirect Release to a same-named replacement.
3. Windows directory-entry durability is explicitly capability-reported separately from file-content sync. Do not claim directory fsync support on Windows where `walSnapshotDirectorySyncSupported` is false.
4. The injectable `syncDirectory(path)` callback receives the configured path; its contract must not be confused with the handle-relative namespace operations.

The next meaningful engineering question is whether a retained root-handle owner should be added to the store and lease lifecycle so Release can continue against the original directory after rename, with explicit Close/ownership semantics and retry-safe handle retention. Do not introduce that API change without tracing all store constructors, lease release paths, and cleanup ownership.

## Existing regression coverage observed

- Windows gate lock acquisition/release, reparse-point rejection, root-relative open/identity, and gate rename protection: `host_argument_transaction_mutation_batch_recovery_gate_windows_test.go`.
- Windows marker publish/read/remove, no-replace collision, and replacement-root rejection: `host_argument_transaction_recovery_lease_marker_root_windows_test.go`.
- Windows pinned-directory behavior across root pathname replacement for relative create/link/read/unlink primitives: `host_argument_transaction_store_directory_windows_test.go`.
- Common epoch tests cover monotonic increments, replacement-root rejection, malformed/zero values, and exhaustion; the Windows epoch implementation is selected by build tags.

These are source-level observations only. They are not evidence that the Windows tests have compiled or executed successfully.

## Validation status

The latest observed push run #23069 (`48733762924`) failed both Go 1.23 and Windows native jobs with `steps: null` and `logs_url: null`. No test command execution is evidenced. Keep format, compile, unit, race, vet, and native Windows validation marked **unverified** until an actionable runner produces logs and passing results.

## Next work

1. Reconcile `DEVELOPMENT_STATUS.md`, `DEVELOPMENT_PLAN.md`, and session handoffs with the actual Windows implementation so stale claims do not cause duplicate work.
2. Trace lease Release and root-handle ownership end-to-end; decide whether a retained root directory handle is required to guarantee cleanup after root rename.
3. If implementing retained ownership, add explicit store/lease Close semantics, retryable cleanup after failures, and Windows tests for rename between Acquire and Release; preserve existing API compatibility where possible.
4. Run focused Windows Recovery Lease tests, the complete Go 1.23 suite, race tests where supported, vet, and Linux regression tests on runners with actionable step logs.
5. Do not mark any authored test complete until it has actually run and passed.
