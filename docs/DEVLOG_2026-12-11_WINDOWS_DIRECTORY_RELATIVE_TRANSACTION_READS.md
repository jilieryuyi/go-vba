# Windows directory-relative transaction reads

Date: 2026-12-11

## Implementation

Added a Windows-specific transaction-store directory backend using only the Go standard library and the native ntdll entry point:

- Open the configured root with CreateFile using FILE_FLAG_BACKUP_SEMANTICS and FILE_FLAG_OPEN_REPARSE_POINT.
- Verify the opened handle is a directory, compare it with the identity captured by the store, and reject a root reparse point.
- Open child entries with NtCreateFile and OBJECT_ATTRIBUTES.RootDirectory set to the verified directory handle. This anchors child lookup to the opened directory rather than re-resolving the root path.
- Use FILE_OPEN_REPARSE_POINT and FILE_NON_DIRECTORY_FILE for child opens, then inspect the opened handle and reject reparse points/directories/non-regular entries.
- Enumerate entries using ReadDir on the opened directory handle.

Added Windows-only tests:

- TestWindowsTransactionStoreDirectoryRelativeRead covers a normal relative read, rejects a directory entry, rejects path traversal, and rejects a replaced root.
- TestWindowsTransactionStoreDirectoryEnumerationUsesHandle covers handle-based enumeration.

No external module dependency was added; go.mod remains on Go 1.23.

## Platform boundaries

This change only closes the Windows read/enumeration path:

- Windows publication still uses pathname-based CreateTemp + hard-link publication. It is not yet equivalent to Linux openat/linkat/unlinkat.
- Windows directory-entry sync remains explicitly unsupported under the repository's existing !unix capability contract. The helper validates the root handle and uses the same documented best-effort fallback; it does not claim a durable directory flush.
- Non-Linux/non-Windows targets retain their pathname-based fallback.
- Linux retains the stronger directory-relative read/create/link/unlink/directory-sync implementation.
- Parent path hierarchy trust and runtime NT API behavior still require real Windows validation.

## Commits

- 633817ec2f0efbab9eb2af20e3144bf65f3a68c4 — add Windows directory-relative reader and handle opener.
- 254912a9f278dd5e087783ebee4c9ee5e3a74ab8 — isolate the non-Linux/non-Windows fallback with build tags.
- de4078b2e716e59297b5ca226f4a49aee71d8d59 — complete Windows publication and sync fallback symbols.
- ec202cea18cec9ca9a0581712ee41c3450d2b0be — complete Windows helper imports.
- 0bbf86fcd57a0aa5673a85358492b4934805b67d — add Windows relative-read regressions.
- 13c1d37a3a34487389c888c83bd72043718e8ef8 — preserve explicit unsupported directory-sync behavior on Windows.

## Validation

GitHub Actions run #22053 (run ID 48621599257) completed with both Windows and Go 1.23 jobs marked failure, but each job reports steps: null and has no logs URL. The run is non-diagnostic; no compile, test, or platform pass is claimed. The Windows native NtCreateFile path has not yet been executed in a Windows runner with actionable logs.

## Next

1. Add Windows-native relative temp creation using NtCreateFile with FILE_CREATE and an exclusive random name.
2. Implement and test no-replace handle-relative publication and cleanup using native file-information operations, or document a deliberately weaker fallback until safe.
3. Keep Windows directory sync capability explicitly unsupported unless a verified native durability mechanism is available.
4. Add Windows reparse-point tests where CI permissions permit.
5. Obtain actionable CI logs and run gofmt, Linux focused/full/race/vet tests, and Windows compile/tests.
