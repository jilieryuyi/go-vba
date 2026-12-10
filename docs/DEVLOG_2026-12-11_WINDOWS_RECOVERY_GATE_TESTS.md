# Windows Recovery Gate regression coverage

Date: 2026-12-11

## Windows-specific tests

Added Windows-only coverage for the native `LockFileEx` implementation and the Windows path opener:

- `TestWindowsRecoveryGateLockFileExAcquisitionAndRelease` opens two handles to the same gate, acquires the native lock through the first, closes that handle, then verifies the second handle can acquire the lock. Cross-process contention is already exercised by the repository's subprocess-based gate test. This test intentionally does not infer same-process overlapping-lock behavior from a second handle.
- `TestWindowsRecoveryGateOpenRejectsReparsePoint` creates a file symlink at the gate path when Windows permissions allow it, attempts Acquire, and checks that the external target content and reparse entry remain unchanged. It skips if symlink creation is unavailable.

## Validation status

No Windows or Linux test pass is claimed until CI reports the result. The preceding run's job-log download returned 404 and its artifact list was empty, so the earlier failures remain undiagnosed.

## Remaining security boundary

Windows currently uses the portable `Lstat` / `OpenFile` / `SameFile` opener. Post-lock identity validation detects a path replacement that occurred before the check, but cannot prevent a hostile writer from swapping the path immediately afterward. Protect the store directory from untrusted writers; a stronger Windows-specific handle-relative implementation and file-ID verification remain future work.
