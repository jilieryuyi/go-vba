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

## Windows Recovery Lease root-relative follow-up

Date: 2026-12-11

- Split the Windows marker and epoch-read implementations away from the generic `!linux` fallback.
- Added Windows marker reads through a verified root directory handle, with reparse-point/directory rejection and a 64 KiB bound.
- Added Windows marker publication using an exclusive temp entry, handle-based flush, no-replace hard-link publication, and handle-based temp unlink. Marker removal now opens the child relative to the pinned root with DELETE access and applies deletion to that handle.
- Added Windows Epoch reads relative to the verified root handle, bounded to nine bytes.
- Added Windows Epoch increment with an operation-gate-protected read, exclusive relative temp creation, flush, and atomic `NtSetInformationFile(FileRenameInformation)` replacement relative to the same root handle.
- Added Windows regressions for marker publish/read/remove, collision preservation, temporary-name cleanup, and root replacement rejection.
- Commits: marker read/remove `412a66a17af9c7f2b5c5e5c443542733fdebf885`, marker publication `ea2f0473779ec7dc74a51784c2e1606ded755243`, epoch read `fac371d203d1ae77f80c3cdce44b138f0defab3f`, epoch write `46085633f23e5ec65eb230ce30dca8de803e9ee6`, random-source correction `7a2bb97c8192501797ae1b93f4c0e28501a3d7ad`, Windows marker regressions `8c9731d274f751b7180fd53d553514e2e09d011f`.
- Remaining audit items: temp-orphan cleanup still needs a Windows root-relative implementation; the durability sync callback currently resolves the configured root pathname after the handle-relative namespace operation and must be audited/reworked so it flushes the pinned directory identity; add epoch monotonicity, max-value, malformed-file, and failure-injection tests.
- Validation remains unverified. Push run #23041 (`48731070665`) failed both Go 1.23 jobs with `steps=null` and no job logs. This is not evidence of compilation or test failure, and is not a pass. No local Windows execution was performed.
- Do not mark this hardening complete until Windows compile/tests and Linux full/race/vet/format checks execute successfully on assigned runners.

## Follow-up hardening pass

- Reused the existing Windows transaction-store publication protocol for recovery lease markers instead of maintaining a second hand-written sequence. This preserves write/short-write/sync/link/unlink/close errors and the protocol's cleanup retry behavior.
- Changed Windows epoch reads to use `io.ReadAll(io.LimitReader(file, 9))`, ensuring the corruption check observes the complete bounded payload rather than relying on a single `Read` call.
- Recovery marker read/remove now preserve file and directory handle close failures rather than silently discarding them. Marker publication also reports directory-handle close failure.
- Follow-up commits: `4fcffa6deb0e663672d1c6d931ac99321c7f8295`, `3062b0154d63b1ad16638954649f4f6ee05bb6c3`, `ab003462566a0d562a9204e9d14bd3b1b609e52f`, `4816a591763a97939b2da743d830dbcf6f9d4460`, `bb1756936ab941e56b6ff4735b0bf4bcc1746a5f`.
- Validation: no push workflow run was returned for these follow-up commits. No Go compile, Windows test, Linux test, race, or vet result is available. These changes remain unverified and must not be treated as passing.

## CI retry result

- Follow-up documentation commit triggered Go workflow run #23048 (`48731652229`).
- Both Go 1.23 Linux and Windows native jobs failed immediately again; the jobs endpoint exposed no steps or logs.
- Retried both failed jobs once. The retry also failed immediately with no steps; downloading either job log returned Azure `BlobNotFound`.
- This strongly indicates a runner/log artifact provisioning problem, but it does not prove the source compiles or fails. The repository remains unvalidated on this revision.

## Recovery epoch cleanup and validation expansion

- Windows epoch updates now aggregate temporary-handle cleanup failures and directory/file handle close failures instead of silently discarding them.
- Windows epoch directory durability now uses `dir.Sync()` through the already verified/pinned directory handle when no caller-provided sync callback is supplied. A caller-provided callback remains supported for compatibility and still needs a separate audit because its signature accepts a path.
- Expanded shared recovery epoch regressions to reject short, zero, oversized, and exhausted (`MaxUint64`) persisted values. Existing monotonic increment and root replacement tests continue to exercise the platform-specific implementation on Linux and Windows.
- Commits: `36341295d73680e85ccda3d2e0c2d3aaaa1cf142`, `ffd8691a3e3d538b931bf8485d7e07cab89d39f9`, `4cf2a7440831034a90e74323c2292c5cfd1fc178`, `b774e32922dfbbdae78d850f6a69b04823cf731b`.
- Validation: GitHub Actions did not return a push run for the code commits above. No local checkout/Go toolchain execution is available in this session. Formatting, Linux tests, race, vet, Windows cross-compilation, and native Windows tests remain unverified. In particular, Windows directory `Sync` behavior must be confirmed on a real Windows runner.
- Remaining risks: the optional caller-supplied directory sync callback is still path-based by API contract; orphan temp cleanup on Windows remains outstanding; epoch read/write and marker lifecycle need Windows failure-injection coverage.

## Windows root-relative orphan recovery-temp cleanup

- Added a Windows implementation of `cleanupRecoveryTempsAtRoot`. It enumerates entries through the already verified root directory handle, matches only the caller-supplied operation-specific prefixes and `.tmp` suffix, opens each candidate relative to that handle with DELETE access and reparse-point protection, verifies the opened handle is a regular non-reparse file, then unlinks through the handle.
- Concurrent disappearance is treated as benign; other open, metadata, unlink, and close errors are retained. The directory handle close error is also joined into the result.
- The prior Windows Epoch directory-sync change to `dir.Sync()` was reverted. The repository's Windows durability contract intentionally follows `syncWALSnapshotDirectory` and reports directory-entry sync as unsupported/best-effort; claiming a pinned directory flush without native-runner evidence would overstate durability. The callback remains path-based by API design.
- Commits: `bb1a412c22fd31de56b732889d455b8e2268c6bf`, `677e2913f6573385cd2edf47af2a04cf416f5736`, `d632dcfc7237829f781e67ca0a6033ae05f22c1b`.
- Validation: not yet executed. Shared cleanup tests cover operation-prefix scoping, symlink rejection (where symlink creation is permitted), and replacement-root rejection, but Windows-native execution and cross-compilation remain required. No passing test claim is made.

## CI retry after Windows cleanup integration

- Latest cleanup implementation documentation commit: `86f5785ffa1c91a7a322f60a99ce18af410564f2`.
- Push workflow run #23058 (`48732424171`) was created and completed with failure. Both jobs (`Test (Go 1.23)` and `Windows native Automation (Go 1.23)`) reported `steps: null` and `logs_url: null`.
- Retried failed jobs once. Both retry jobs again completed with failure and still returned no steps or log URL. This does not identify a source-level failure and provides no evidence of successful compilation or tests.
- The repository tree and implementation were read back from `main`; this is source inspection only. No local Go execution is available in this session.
- Current Windows cleanup review: the directory handle requests list-directory access; child opens are relative to that handle and include `FILE_OPEN_REPARSE_POINT` plus `FILE_NON_DIRECTORY_FILE`; the handle is checked for directory/reparse attributes and regular-file mode before handle-based unlink. Shared regression tests exercise prefix scoping, symlink rejection where permitted, and root replacement. These Windows-specific paths still require an actual Windows test run.
- Do not treat runner startup/log provisioning failures as either a passing or failing source test result. CI remains a release gate.

## Follow-up build-constraint correction

- Source inspection found `host_argument_transaction_recovery_temp_cleanup_fallback.go` still used `//go:build !linux`, unlike the other recovery fallbacks, which already use `!linux && !windows`.
- Because a Windows-specific implementation also exists, the old fallback constraint could include both files on Windows and produce a duplicate `cleanupRecoveryTempsAtRoot` declaration. Corrected the fallback constraint to `!linux && !windows` in commit `c65932dc48fcb5bb9ba7f7bcc4d8fc7d36839a3d`.
- Audited the other recovery-related fallback files; their constraints already exclude Windows.
- Push workflow #23060 (`48732866664`) completed as failure for both Linux and Windows jobs, but both returned `steps: null` and `logs_url: null`. Thus the correction has not yet been confirmed by a compiler or test runner.
- Explicit gate: run Linux tests, race detector, vet, Windows amd64/arm64 cross-compilation, and Windows-native tests in a runner that returns usable logs before marking this fix validated.

## Cross-platform recovery-temp cleanup hardening

- Linux cleanup previously discarded `syscall.Close(fd)` and deferred directory close errors. It now aggregates file-stat, file-close, unlink, and directory-close failures with `errors.Join`, and continues across independent entries while retaining failures.
- Linux and portable fallback cleanup now reject empty operation prefixes. Empty prefixes no longer match every `.tmp` entry.
- Both implementations validate candidate entry names before pathname/dirfd operations.
- Portable fallback now reports per-entry stat/remove failures with context and aggregates them rather than silently losing later cleanup diagnostics.
- Added shared regression test `TestRecoveryTempCleanupIgnoresEmptyPrefix`.
- Commits: `078f669253539185b9b885843eb800f79e147d6e`, `fa9ad82ee0dbe9fd5848a3617b963aad81e23ef3`, `2af09b2002856017f350dad870eac9836ed4ea78`.
- Workflow #23064 (`48733280942`) completed as failure; both jobs again returned `steps: null`, `logs_url: null`, and the run had no artifacts. No compile, test, race, vet, or native Windows result is available. Treat these changes as unvalidated until a runner returns actual output.

## Linux recovery-temp special-file regression

- Added Linux-only `TestRecoveryTempCleanupRejectsFIFO`: creates an operation-scoped FIFO, runs cleanup, requires a rejection error, and verifies the FIFO entry remains present.
- This specifically exercises the `O_NONBLOCK` + `fstat` regular-file gate so recovery cleanup cannot block while opening a FIFO or remove a non-regular entry.
- Commit: `d525c5281973d13c749b6de56b2b3215628916f0`.
- No workflow run was returned immediately for this commit; no test execution is claimed. Existing runner failures without job steps/logs remain unresolved.

## Linux recovery cleanup continues across mixed entries

- Added `TestRecoveryTempCleanupContinuesAfterNonRegularEntry`.
- The fixture creates both an operation-scoped FIFO and a regular orphan. Cleanup must return an error for the FIFO, preserve that FIFO, and still remove the independent regular orphan. This verifies best-effort processing plus aggregate error reporting in a mixed directory.
- Commit: `aaa87e7edfeaa8de960a4d6e77b338f8e55c394c`.
- No workflow run was returned for this commit at inspection time. No test pass is claimed; Linux execution and Windows native validation remain outstanding.
