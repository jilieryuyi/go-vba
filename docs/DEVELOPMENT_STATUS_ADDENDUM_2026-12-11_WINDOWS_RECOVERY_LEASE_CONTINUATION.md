# GoVBA continuation checkpoint — Windows Recovery Lease ownership and validation

Date: 2026-12-11

## Audit correction

The preceding checkpoint incorrectly stated that Windows Recovery Lease marker and epoch operations still used pathname-based `!linux` fallbacks. A fresh recursive tree and source audit found dedicated Windows implementations already present:

- Gate open/identity: `host_argument_transaction_mutation_batch_recovery_gate_open_windows.go`.
- Marker read/remove: `host_argument_transaction_recovery_lease_marker_root_windows.go`.
- Marker no-replace publication: `host_argument_transaction_recovery_lease_marker_publish_windows.go`.
- Epoch read/write: `host_argument_transaction_mutation_batch_recovery_epoch_read_windows.go` and `...epoch_write_windows.go`.
- Temp cleanup: `host_argument_transaction_recovery_temp_cleanup_windows.go`.

These use the Windows transaction-store NT handle-relative directory and child-entry primitives. The previous checkpoint's proposed "migrate all operations to handle-relative calls" would duplicate existing work and must not be followed as written.

Corrected source audit: [DEVLOG_2026-12-11_RECOVERY_LEASE_PLATFORM_AUDIT.md](DEVLOG_2026-12-11_RECOVERY_LEASE_PLATFORM_AUDIT.md), commit `10e707a`.

## Actual remaining ownership question

Each Windows Recovery Lease namespace operation opens its own verified directory handle and performs its child operations relative to that handle. The store/lease structs retain the canonical root path and `os.FileInfo` identity, not a persistent native root handle.

This provides in-flight operation anchoring and fails closed when a later operation sees a replacement root. It does not guarantee that a lease can Release against the original directory if the configured root is renamed between Acquire and Release: Release may be unable to reopen the old root path. Do not redirect cleanup into a same-named replacement.

Next code task: trace store and lease ownership from construction through Acquire, marker publication, Release retry, and final cleanup. Decide whether a retained root-handle owner with explicit lifetime/Close semantics is required. Any implementation must preserve retryable cleanup and avoid leaking native handles.

## Existing Windows regression coverage

- Gate lock, reparse-point rejection, root-relative open/identity, and gate rename protection.
- Marker publish/read/remove, no-replace collision, and replacement-root rejection.
- Pinned transaction-store directory handle survives root pathname replacement for relative create/link/read/unlink.
- Common epoch tests cover monotonic increments, malformed/zero values, replacement-root rejection, and exhaustion; Windows-specific epoch code is selected by build tags.

The tests are authored; their execution is still unverified.

## CI evidence

Push run #23069 (`48733762924`) ended with both Go 1.23 and Windows native jobs failed, but the Jobs API returned `steps: null` and `logs_url: null`. This does not establish a source-level test failure and does not establish a pass. Keep formatting, compilation, unit tests, race, vet, and native Windows checks unverified until actionable runner logs are available.

## Mandatory quality gate

- Every test case must actually execute and pass.
- Run gofmt, `go test ./...`, `go test -race ./...` where supported, and `go vet ./...`.
- Run focused Windows Recovery Lease tests and Windows amd64/arm64 cross-compilation.
- Preserve Linux descriptor-relative behavior and rerun its regression suite.
- Never weaken or skip checks to manufacture a green result.

GoVBA remains a VBA language/runtime project. Office-specific integration belongs behind the Host Adapter boundary; do not duplicate the user's existing Go Office kernel.
