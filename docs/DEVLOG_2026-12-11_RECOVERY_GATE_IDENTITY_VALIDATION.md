# Recovery Gate opened-file identity validation

Date: 2026-12-11

## Change

The recovery gate is locked through an open file descriptor, while cooperating processes locate it by pathname. If the directory entry is replaced between open and lock acquisition, one process could otherwise hold a lock on an unlinked object while another process locks the replacement.

The acquisition path now validates identity immediately after the OS lock succeeds:

1. `file.Stat()` must report a regular file.
2. `os.Lstat(path)` must report a regular file (not a symlink).
3. `os.SameFile(opened, current)` must be true.

On mismatch or inspection failure, acquisition closes the descriptor, releases its in-process semaphore reference, and returns an error without entering the critical section.

## Tests

- `TestRecoveryGateIdentityRejectsPathReplacement` holds the original file descriptor, renames the path, installs a replacement, and verifies validation rejects the split identity without modifying either file.
- `TestRecoveryGateIdentityAcceptsUnchangedPath` covers the normal path.

Production commit: `01150d1bc0e6692a16e248b89b720279e1ffe0cf`.

Test commit: `29582a9de78ff2f705a2b7de1c4ebff9b28548fe`.

## Security boundary

The check narrows and detects replacement during open/lock acquisition, but it cannot prevent a hostile writer from replacing the pathname immediately after validation. The storage directory must be writable only by trusted participants. Eliminating the remaining pathname TOCTOU race requires a stronger directory-handle-relative protocol and platform-specific file identity handling; this change does not claim that stronger guarantee.

## Validation

CI pending. No local test or CI pass is claimed.
