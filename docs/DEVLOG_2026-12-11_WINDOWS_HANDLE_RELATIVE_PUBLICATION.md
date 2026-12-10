# Windows handle-relative transaction publication

Date: 2026-12-11

## Implementation

Completed the Windows transaction-store publication path using native NT handle-relative operations, keeping the Go 1.23 baseline and adding no external dependency.

The Windows publisher now:

1. Opens and validates the store directory handle, including the captured directory identity and root reparse-point rejection.
2. Allocates a random staging name and creates it with NtCreateFile using OBJECT_ATTRIBUTES.RootDirectory and FILE_CREATE. Creation is exclusive and relative to the pinned directory handle.
3. Writes the encoded record and flushes file contents with File.Sync.
4. Publishes the final immutable name using NtSetInformationFile / FileLinkInformation. The link's RootDirectory is the same pinned directory handle and ReplaceIfExists is false.
5. Maps STATUS_OBJECT_NAME_COLLISION to os.ErrExist, preserving the immutable no-replace contract.
6. Marks the staging name for deletion with NtSetInformationFile / FileDispositionInformation, using the opened staging-file handle rather than resolving a path.

The directory handle now requests FILE_ADD_FILE in addition to list/read-attributes/synchronize access. The staging file requests DELETE so link and disposition operations have the required handle rights.

Added TestWindowsTransactionStorePublicationIsRelativeAndNoReplace. It verifies publication, readback, collision mapping, preservation of the original record, and absence of leftover staging entries.

## Platform boundaries

- Windows publication no longer uses CreateTemp, os.Link, or os.Remove path-based operations. Staging creation, hard-link publication, and staging deletion are anchored to the verified directory handle.
- Windows directory-entry durability is still explicitly unsupported by the existing !unix contract. File content is flushed before publication, but the parent directory entry is not claimed power-loss durable.
- Linux continues to use openat/linkat/unlinkat and directory fsync.
- Other non-Linux/non-Windows platforms retain the portable pathname fallback.
- Native NT API structure layouts and behavior must still be validated on actual Windows runners. No platform pass is claimed based solely on code inspection.

## Commits

- 0c03e8bcf97e8e8ffe07489f6d27c559a88a9896 — initial Windows handle-relative create/link/delete implementation.
- 3ef5264173d5bff0777815758ee6b4cae8feea4e — narrow staging-file access mask.
- 4bc7a8e5d3d49aa1e23e7924aed545c4a30292e8 — Windows no-replace publication regression.
- 3b9f400b166f1ee22d93d5b7054bfb057457fbe8 — grant required directory/file handle rights and keep NT buffers alive across syscalls.

## Validation

Latest Actions run 48622506141 (#22061) reports both Go 1.23 and Windows native Automation jobs as failed, but both jobs have steps:null and logs_url:null. This is non-diagnostic runner evidence; no compilation or test pass is claimed. In particular, NtCreateFile and NtSetInformationFile behavior still requires execution on Windows.

## Next

1. Obtain actionable Windows CI logs and run Windows amd64 tests.
2. Add Windows fault injection for staging write, file flush, hard-link publication, and delete disposition.
3. Test process termination at each publication boundary and verify recovery ignores/removes uncommitted staging files safely.
4. Decide and document a Windows directory-entry durability mechanism only after validating an actual native flush strategy.
5. Run Linux full/race/vet and Windows cross-compile/test validation.
