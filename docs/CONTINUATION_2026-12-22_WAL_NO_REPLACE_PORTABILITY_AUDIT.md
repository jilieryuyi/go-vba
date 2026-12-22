# WAL no-replace cleanup portability audit — 2026-12-22

## Plan update

- [x] Re-read the current main-branch WAL cleanup implementations for BSD, AIX, and Solaris after the FreeBSD quarantine-collision regression.
- [x] Confirm the FreeBSD 15.1+ path uses descriptor-relative `renameat2(RENAME_NOREPLACE)`, bounded to eight collision retries, and fails closed on unsupported-filesystem errors.
- [x] Confirm the BSD shared implementation gates the atomic quarantine path by FreeBSD kernel release; older FreeBSD and OpenBSD/NetBSD/DragonFly use descriptor-relative unlink and retain an explicitly documented final-component race limitation.
- [x] Confirm AIX/Solaris use pinned-directory `openat` and identity/single-link checks, but do not expose an atomic no-replace quarantine path; the test hook is explicitly rejected rather than silently emulated.
- [x] Review official rename/renameat manuals for OpenBSD, NetBSD, DragonFly, AIX, and Solaris. Their documented interfaces replace/remove an existing destination; none of these reviewed interfaces exposes a no-replace flag. Do not use ordinary rename as a substitute. This is a verified negative finding for the documented interfaces, not a claim that no vendor/private extension can exist.
- [x] Add deterministic FreeBSD WAL snapshot-quarantine tests to the existing `host_argument_transaction_registry_wal_freebsd_test.go`: collision exhaustion (`EEXIST`, exactly eight attempts), non-collision syscall failure (`EIO`, one attempt), missing-entry handling (`ENOENT`, no-op), successful restoration of the original inode/payload after a post-quarantine validation error, and preservation of the quarantined inode/payload when restoration itself fails. Existing coverage also verifies restoration failure does not overwrite a replacement at the original name.
- [ ] Add further deterministic collision/replacement/restore tests for any additional platform primitive once its availability is verified. Keep tests grouped; do not create per-case files.
- [x] Where no safe primitive is available, preserve the documented final-component race but improve the OpenBSD/NetBSD/DragonFly/AIX/Solaris snapshot-temp cleanup to enumerate, open, identity-check, and unlink relative to the pinned directory descriptor; keep the residual check-to-unlink race explicit.
- [ ] Run focused tests, full Go tests, race, vet, Checkptr, and cross-builds on functioning native runners. Do not mark runtime validation complete from queued jobs.
- [x] Add grouped platform-fallback regressions for verified orphan removal and replacement-after-enumeration preservation in `host_argument_transaction_registry_wal_unix_fallback_test.go`.

## Audit findings

The current FreeBSD 15.1+ quarantine flow uses a no-replace rename before inspecting the quarantined inode and unlinking it. The retry budget is eight; repeated `EEXIST` returns an error without mutating the original entry. The regression is in `host_argument_transaction_registry_wal_freebsd_test.go`, alongside the other FreeBSD WAL cleanup tests.

The common BSD implementation deliberately limits the atomic path to FreeBSD releases for which the syscall is known to exist. The older FreeBSD and other BSD fallback still performs descriptor-relative unlink after checking the opened inode. That avoids path re-resolution and symlink following, but it does not eliminate the final-component replacement race between verification and unlink.

AIX/Solaris likewise pin and validate the directory descriptor and open the marker without following symlinks, but removal ends in `unlinkat`. The implementation rejects the pre-quarantine hook because it has no atomic quarantine primitive. No safe platform-specific no-replace rename API was established by this source inspection; this remains an audit item, not a completed portability claim.

## Cross-platform API evidence (2026-12-22)

The following official manuals/source references were reviewed for the documented native interfaces:

- [OpenBSD rename(2)](https://man.openbsd.org/rename.2): exposes rename/renameat and documents removal of an existing destination.
- [NetBSD renameat(2)](https://man.netbsd.org/renameat.2): exposes rename/renameat and documents removal of an existing destination.
- [DragonFly rename(2)](https://man.dragonflybsd.org/?command=rename&section=2): exposes rename/renameat and documents removal of an existing destination.
- [IBM AIX rename/renameat](https://www.ibm.com/docs/en/aix/7.2.0?topic=r-rename-renameat-subroutine): documents replacement of an existing target; no no-replace flag is exposed by this interface.
- [Oracle Solaris renameat(2)](https://docs.oracle.com/cd/E88353_01/html/E37841/renameat-2.html): documents removal of an existing target; the documented interface has no no-replace flag.

Conclusion: do not implement quarantine on these targets using plain rename/renameat. Keep the existing descriptor-relative validation/unlink fallback and its explicitly documented final-component race limitation until a target-specific, documented atomic primitive is verified. The review does not rule out non-public or vendor-specific extensions; such an extension must be supported by primary documentation and native tests before use.

FreeBSD syscall provenance was rechecked against the actual release source, not only the stable branch: the `release/15.1.0` source tree contains syscall 602 (`SYS_renameat2`) in `sys/sys/syscall.h`, its entry in `sys/kern/syscalls.master`, and the `sys_renameat2` implementation in `sys/kern/vfs_syscalls.c`, which forwards the flags to `kern_renameat`. The implementation rejects unknown flags and handles `AT_RENAME_NOREPLACE`; its source explicitly notes that filesystems may not implement the operation and can return `EOPNOTSUPP`. The same syscall is present in `releng/15.1`, `stable/15`, and `releng/15.2` source snapshots inspected. This supports the existing `osreldate >= 1501000` gate for the 15.1 release line; keep the fail-closed filesystem behavior. The existing `TestFreeBSDWALLeaseRenameat2VersionGate` covers values immediately below and at the threshold.

## Pinned-directory fallback implementation (2026-12-22)

- Replaced pathname/glob-based stale snapshot-temp cleanup on OpenBSD, NetBSD, DragonFly, AIX, and Solaris with descriptor-relative enumeration, `openat(O_NOFOLLOW|O_NONBLOCK)`, inode/single-link verification, and `unlinkat`.
- This prevents parent-directory path replacement from redirecting cleanup and rejects a replacement installed after enumeration. It does **not** make the final component identity-conditional: a replacement can still race between the opened-file identity check and `unlinkat`. The implementation and tests deliberately do not claim to eliminate that race.
- Directory sync is performed after successful mutation, and also on a clean pass so a retry can persist a prior cleanup whose directory sync failed, except on AIX: IBM documents that `fsync` requires a write-open descriptor and applies to regular files, while the pinned directory descriptor is read-only. `fsync_range` is not documented as a directory-metadata sync primitive either. AIX cleanup therefore avoids an unsupported directory `Sync`; directory-entry crash durability remains an explicit limitation.
- Added two grouped tests in `host_argument_transaction_registry_wal_unix_fallback_test.go`: verified orphan removal and preservation of a replacement installed after enumeration.
- Runtime/native validation remains pending; these targets are not represented by the currently queued Ubuntu/macOS/Windows jobs.

## CI checkpoint

- Latest inspected main HEAD before the fresh-stream fix: `967206306613f84708d146afcf872004d2b4bab5`.
- Push workflows #28755 and #28754 (including the repeated-scan regression) were queued; Ubuntu Test, Windows native Automation, and macOS Unix validation had no assigned runners and no executed steps.
- The Linux workflow includes AIX ppc64 and Solaris amd64 cross-compilation; the macOS workflow includes FreeBSD, OpenBSD, NetBSD, and DragonFly cross-compilation. These jobs are relevant to this implementation, but their results remain unavailable while queued.
- No CI test, race, vet, Checkptr, or cross-build result is available; no pass is claimed. Refresh Actions after each subsequent push and inspect logs when runners start.

## Latest implementation checkpoint

- Added `TestFreeBSDWALSnapshotQuarantineCollisionExhaustionPreservesEntry` to the existing FreeBSD WAL test file. The injected rename primitive returns `EEXIST` on every call; the test checks exactly eight attempts, `removed == false`, and preservation of the original inode and bytes.
- Initial test commit: `a5cfbb49e3d28f9fce297b1ab76297dc44a77229`; assertion correction: `5296b8baf91ad7bf26e346d1bb5c7e191ceb3e7f`; additional syscall-failure coverage: `37d19ab397c554357b342687f03f2bf55b8a9876`.
- This regression is source-added but not yet runtime-validated: the GitHub Actions runners have remained queued in the observed snapshots.

## Progress

Audit slice: **complete (4/4 inspection checks)**.
FreeBSD quarantine regression coverage: **implemented (5 targeted tests added across this audit slice; runtime validation pending)**.
Cross-platform portability implementation: **partially implemented; pinned-directory cleanup landed for five targets, final-component race remains**.
Runtime validation: **pending (0%)**.

- Follow-up correctness fix: each cleanup pass now opens a fresh directory stream using `openat(pinnedFD, ".", O_RDONLY|O_CLOEXEC)` and verifies that stream's inode matches the pinned directory before enumeration. This avoids depending on directory Seek/lseek support and prevents a previous ReadDir offset from hiding entries on a later pass. The grouped repeated-cleanup regression covers two passes through the same retained directory handle.

- Fresh-stream follow-up: replaced the earlier directory Seek approach with a separate openat(pinnedFD, ".") descriptor per cleanup pass. This is more portable than assuming directory descriptors support lseek and isolates enumeration offsets. The scan descriptor is identity-checked against the pinned directory before acting on entries.
- CI configuration review: confirmed the Linux job cross-compiles AIX ppc64 and Solaris amd64 test binaries, while the macOS job cross-compiles FreeBSD, OpenBSD, NetBSD, and DragonFly test binaries. Native runtime tests for those OSes remain unavailable in the current queued workflows.

- FreeBSD release-gate resolution: checked the tagged `release/15.1.0` kernel source, not merely `stable/15`. Syscall 602 is present in the release syscall table and header, and the kernel implementation forwards flags to `kern_renameat`. Therefore the existing 15.1.0 release-date threshold is retained; no speculative threshold change is needed. Filesystem-level `EOPNOTSUPP` remains a hard failure. The grouped version-gate test already covers 1500999 and 1501000.

- AIX sync correction: skipped `os.File.Sync` on the pinned directory descriptor on AIX. IBM's AIX documentation states that `fsync` requires a descriptor opened for writing and documents it for regular files; the current directory descriptor is read-only. IBM also documents `fsync_range` as not requiring write access, but does not establish it as a directory-metadata durability primitive. Avoid returning a spurious sync error on every clean AIX pass; explicitly retain the directory-entry crash-durability limitation pending native validation or a documented directory sync API.
- FreeBSD 15.1 release gate: verified the tagged `release/15.1.0` source contains syscall 602 and the `sys_renameat2` implementation. Existing `osreldate >= 1501000` gate is retained, and the grouped boundary test already covers values 1500999 and 1501000.
