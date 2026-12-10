# Windows handle-based Recovery Gate protection

Date: 2026-12-11

## Implementation

The Windows build now has a native gate opener instead of sharing the portable `Lstat` / `OpenFile` path. It calls `CreateFileW` with `FILE_FLAG_OPEN_REPARSE_POINT`, checks the resulting handle's file attributes and type, and rejects reparse points, directories, and non-disk objects.

The share mode includes `FILE_SHARE_READ | FILE_SHARE_WRITE` but intentionally excludes `FILE_SHARE_DELETE`. This matters for correctness, not just hardening: Windows will not allow the gate directory entry to be renamed or deleted while any cooperating process holds the handle. Therefore a second process cannot acquire a lock on a newly created replacement inode while the first process still holds the old gate handle.

## Regression coverage

- Existing Windows test verifies a reparse-point gate is rejected without modifying its target.
- Existing Windows test exercises native `LockFileEx` acquisition and release.
- New `TestWindowsRecoveryGateHandlePreventsRenameUntilClose` verifies rename fails while the gate handle is open and succeeds after close.

## Scope and validation

This closes the gate-file rename/delete replacement window on Windows while a handle is open. The store root and parent directories still need trusted permissions; an attacker who can replace parent directory components is outside this guarantee. CI run `48613863453` was queued when this note was written. Previous runs' jobs returned no steps, logs, or artifacts through the available GitHub endpoints, so there is no verified test result yet.
