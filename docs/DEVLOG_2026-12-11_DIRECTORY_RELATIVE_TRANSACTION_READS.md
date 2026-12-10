# Directory-relative reads for Host transaction stores

Date: 2026-12-11

## Implementation

Added a shared transaction-store directory access layer:

- The store root is opened as a directory handle for each read/list operation.
- The opened directory is checked against the identity captured when the store was constructed.
- Linux opens the root with O_DIRECTORY, O_CLOEXEC, and O_NOFOLLOW.
- Linux reads entries through openat on the verified directory descriptor with O_NOFOLLOW and O_NONBLOCK, then verifies that the opened entry is a regular file before reading.
- Directory enumeration uses ReadDir on the opened directory handle rather than filepath.Glob against the root path.
- Receipt Journal, Commit Evidence, and Mutation Batch Manifest reads now use the shared helper.
- Receipt Journal version enumeration now reads directory entries from the opened directory handle.
- Store constructors canonicalize the created root with filepath.EvalSymlinks before capturing its identity. This preserves supported symlink-root configurations while ensuring the stored root is canonical.

## Regression coverage

Added Linux tests:

- TestTransactionStoreDirectoryReadUsesPinnedDirectoryEntry verifies normal reads, rejects a final-component symlink, rejects a FIFO without blocking, and rejects a replacement directory.
- TestTransactionStoreDirectoryListingUsesOpenedDirectory verifies directory-handle enumeration.

## Commits

- 846eb59ccea4d710dd7fc5b8faa7dbde63653980 — shared store directory handle API.
- 1b25b2991ffe33c8cc50c618863669a47537b13d — Linux openat reader and directory enumeration.
- 58686f95c5b55daff0902fdab63f145e2c9fd0f8 — non-Linux compatibility fallback.
- 4a4edac650f46f151ef15d4cfd355fe891a91e39 — Receipt Journal directory-relative reads and handle-based enumeration.
- e559feaebb8755fcc2460b35833301cdb0d0cba2 — Commit Evidence directory-relative reads.
- c4588b647044e382389318eecaca32786f443e25 — Manifest directory-relative reads.
- e7a400f1ed24dd05dbe7c3a0924f4e0b1aa72fc5 — Linux reader import correction.
- c3242be740893584011259d95d28c62651b3e1ef — Linux regression tests.
- 159fabd991b17262bd8034baa796e79dc4e8cd83 — canonicalize Receipt Journal root.
- 6022de3f22872e7dc0297665505e1b553f71667e — canonicalize Commit Evidence root.
- 367d539c28bef18298ba52257e451c676ace3c93 — canonicalize Manifest root.

## Platform and security boundaries

- Linux file reads are directory-relative and reject final-component symlinks and non-regular files.
- Non-Linux builds retain and validate an opened directory handle for root identity and directory enumeration, but Go 1.23 does not provide a portable directory-relative file-open API. Their final file reads still use a pathname. This fallback must not be described as equivalent to Linux openat protection.
- Save/publication paths in all three stores still use pathname-based temporary-file creation and hard-link publication. The read-side change does not close write-side directory-swap races.
- Parent path components remain part of pathname resolution; the configured parent hierarchy must remain trusted.
- The helper opens and validates the root for each operation, then performs Linux child access relative to that descriptor. It does not keep long-lived descriptors, avoiding a new Close/lifecycle contract for store objects.

## Validation

GitHub Actions run #22023 (run ID 48619429148) failed before exposing actionable job steps. Both Linux and Windows jobs report steps: null; logs are unavailable. No formatting, compilation, unit-test, race, vet, or platform pass is claimed.

## Next

1. Implement directory-relative temporary-file creation, no-replace publication, and cleanup on Linux using the verified directory descriptor.
2. Add a Windows implementation based on directory/file handles and native relative-open semantics, or explicitly retain a documented weaker fallback until that implementation is safe.
3. Audit all three stores' sync paths so directory synchronization targets the verified directory handle, not a re-resolved path.
4. Obtain actionable Linux and Windows CI logs and run formatting, focused tests, full tests, race tests, and vet.
