# Windows root-relative Recovery Gate implementation

Date: 2026-12-11

## Change

The Windows Recovery Gate no longer uses the generic `!linux` pathname fallback for root-relative acquisition or identity validation.

- The `!linux` gate-root and gate-identity fallback files now exclude Windows.
- Windows opens/creates the gate using `NtCreateFile` with `OBJECT_ATTRIBUTES.RootDirectory` bound to a directory handle that has already been checked against the store's captured directory identity.
- The gate open uses `FILE_OPEN_IF`, `FILE_NON_DIRECTORY_FILE`, `FILE_OPEN_REPARSE_POINT`, and synchronous I/O. The resulting handle is checked for regular-file type and rejected if it is a directory or reparse point.
- The gate handle shares read/write but not delete, preserving the lock-file identity while it is held.
- Identity validation reopens the entry relative to the verified directory using `FILE_OPEN` (not `FILE_OPEN_IF`), so validation cannot accidentally create a missing gate as a side effect. It then compares the opened file identity with the locked handle.
- Added Windows tests for root-relative acquisition/identity and rejection of a reparse-point gate without modifying its target.

This change is intentionally limited to the Recovery Gate. Marker read/remove/publication and fencing Epoch read/update still use the non-Linux pathname fallbacks and remain exposed to root-path replacement races. Windows Recovery Lease as a whole is therefore not yet directory-handle anchored.

## Validation boundary

The changes are committed, but no local Windows Go execution is available here. GitHub Actions continues to fail before runner assignment (runner_id=0, empty runner_name, no steps). No formatting, compilation, unit-test, race, vet, or Windows-native test pass is claimed.

## Next

1. Implement Marker read, no-replace publish, and removal relative to the same verified directory handle.
2. Implement Epoch read and atomic replacement relative to that handle, preserving monotonicity and durability semantics.
3. Add root replacement, reparse, no-replace, epoch monotonicity, and cleanup-failure tests.
4. Run all tests on real Linux and Windows runners before declaring the Recovery Lease hardening complete.
