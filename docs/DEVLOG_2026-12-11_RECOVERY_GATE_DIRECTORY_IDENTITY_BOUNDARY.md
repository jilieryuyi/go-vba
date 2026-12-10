# Recovery Gate directory identity boundary — 2026-12-11

## Scope

The per-operation Recovery Gate now protects the gate file entry itself on Windows by opening the reparse-point entry and omitting `FILE_SHARE_DELETE`. Unix rejects a pre-existing symlink with `O_NOFOLLOW`. Both implementations validate that the pathname still identifies the opened regular file after acquiring the OS lock.

These protections do not make an attacker-writable parent directory safe. A writer able to replace an ancestor directory can redirect later pathname operations even when the gate inode itself is protected.

## Required next implementation

Treat the configured Recovery Lease root as a directory identity, not merely a string path:

1. Capture and retain a handle to the opened root directory where the platform supports it.
2. Resolve per-operation gate entries relative to that retained directory handle, with no-follow semantics.
3. On Unix, use directory-descriptor-relative operations (for example, `openat` with `O_NOFOLLOW`) and verify the opened object with `fstat`.
4. On Windows, retain a directory handle opened with backup-semantics/reparse-point controls and use handle-relative native operations where supported. If the required primitive is unavailable in the supported Go/syscall surface, document the exact trusted-parent requirement rather than approximating it with another pathname check.
5. Ensure lease marker, fencing epoch, and gate operations all use the same pinned root identity. A partial migration that pins only the gate while marker operations continue through an untrusted pathname is not sufficient.
6. Keep existing fail-closed behavior for missing roots, non-directory replacements, symlinks/reparse points, and failed cleanup. Do not recreate a root after the store has been opened.

## Regression acceptance matrix

- Rename the configured root and replace its old pathname with a different directory while a store remains open; operations must either continue against the pinned original directory or fail explicitly, never split ownership across roots.
- Replace the root pathname with a regular file; Acquire, CurrentFencingEpoch, validation, stale cleanup, and Release must fail without modifying the replacement.
- Replace an ancestor path where the platform test can do so safely; verify the documented guarantee and trusted-parent limitation.
- Exercise two processes against the same pinned root and prove one shared gate identity.
- Inject open, lock, stat, sync, and close failures; ensure local semaphore references and file handles are released or retained as retryable obligations exactly once.
- Run focused tests, `go test ./...`, `go test -race ./...`, `go vet ./...`, and Windows/Linux CI with actionable job logs.

## Explicit non-claim

The current pathname identity check is a post-lock race detector, not a complete defense against a hostile concurrent parent-directory replacement. Until directory-handle-relative resolution is implemented end-to-end, the Recovery Lease root and its ancestors must be protected from untrusted writers.
