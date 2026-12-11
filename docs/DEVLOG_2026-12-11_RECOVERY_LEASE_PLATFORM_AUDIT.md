# Recovery Lease platform audit — 2026-12-11

## Audit result

Reviewed the current root-relative Recovery Lease implementation and its platform build constraints. This is a source-level audit only; it is not a compile or runtime test result.

### Linux

The Linux path pins the directory inode for each operation and resolves the operation gate, marker, and fencing epoch entries relative to an opened directory descriptor:

- `host_argument_transaction_mutation_batch_recovery_gate_root_linux.go` — `openat` with `O_NOFOLLOW`, then `fstat` regular-file validation.
- `host_argument_transaction_mutation_batch_recovery_gate_identity_linux.go` — reopens the gate relative to the verified root descriptor and compares the opened inode.
- `host_argument_transaction_recovery_lease_marker_root_linux.go` — marker read and unlink via `openat` / `unlinkat`.
- `host_argument_transaction_recovery_lease_marker_publish_linux.go` — temporary marker creation and no-replace link publication relative to one directory descriptor.
- `host_argument_transaction_mutation_batch_recovery_epoch_read_linux.go` and `...epoch_write_linux.go` — epoch read, temporary creation, rename, and cleanup anchored to a verified directory descriptor.

The Linux source has a coherent descriptor-relative design. It still requires actual Linux test and race execution; source inspection alone does not establish correctness.

### Windows and other non-Linux platforms

The build-tagged `!linux` fallback is used by Windows for several Recovery Lease operations:

- `host_argument_transaction_mutation_batch_recovery_gate_root_fallback.go` validates the root pathname, then opens the gate by `filepath.Join(root, name)`.
- `host_argument_transaction_mutation_batch_recovery_gate_identity_fallback.go` validates the root and then checks the gate by pathname.
- `host_argument_transaction_recovery_lease_marker_root_fallback.go` reads and removes markers through pathname-based helpers.
- `host_argument_transaction_recovery_lease_marker_publish_fallback.go` creates, links, and removes marker names through pathname operations.
- `host_argument_transaction_mutation_batch_recovery_epoch_read_fallback.go` and `...epoch_write_fallback.go` use pathname reads, `CreateTemp`, and `Rename` after a root identity check.

Windows has a dedicated gate-file opener (`host_argument_transaction_mutation_batch_recovery_gate_open_windows.go`) that opens the reparse-point entry and omits delete sharing. That protects the gate file handle while open, but it does not make the root-relative marker and epoch operations handle-relative. The repository's separate Windows transaction publisher already demonstrates NT handle-relative create/link/delete operations, but those primitives have not yet been carried into the Recovery Lease store.

## Confirmed boundary

The current root identity checks detect many replacement cases, but the `!linux` check-then-path-operation sequence does not close a hostile concurrent root-directory replacement race. This matches the explicit limitation in `DEVLOG_2026-12-11_RECOVERY_GATE_DIRECTORY_IDENTITY_BOUNDARY.md`: the configured Recovery Lease root and its ancestors must remain protected from untrusted writers until all ownership-state operations use one pinned directory handle.

Do not describe the Windows Recovery Lease root as fully pinned or race-free. Do not add another `Stat` / `SameFile` check and call the issue solved.

## Next implementation slice

1. Reuse or factor the existing Windows NT handle-relative directory/file helpers without introducing a new external dependency.
2. Add Windows root-handle capture and identity validation for the Recovery Lease store.
3. Convert gate open/identity validation, marker read/remove, marker publication, epoch read, and epoch publication to operations relative to that same retained root handle. Do not migrate only one class of entries.
4. Add Windows tests for root rename/replacement during store lifetime, reparse-point rejection, cross-process gate identity, no-replace marker publication, epoch monotonicity, and failure cleanup.
5. Run focused Windows tests, full `go test ./...`, race tests where supported, vet, and Linux regression tests on actionable runners.

## Validation status

GitHub Actions run `48728103901` (commit `e42c6b18a7a414155d1e0493ee98012410478d4d`) failed before either job received a runner: both jobs reported `runner_id=0` and `steps=[]`. No Go compilation or test command ran. All implementation and regression tests in this audit remain unverified until runner allocation is restored.
