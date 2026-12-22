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

FreeBSD syscall provenance was also rechecked: [the FreeBSD source change adding syscall 602](https://cgit.freebsd.org/src/commit/sys/kern/syscalls.master?id=28599a1e5f1b90676a818e0a4818cddd0839ad25) adds renameat2, while [the 15.1 release notes](https://www.freebsd.org/releases/15.1R/relnotes/) document the extended syscall. [The 15.1-STABLE manual](https://man.freebsd.org/cgi/man.cgi?manpath=FreeBSD+15.1-STABLE&query=rename&sektion=2) describes AT_RENAME_NOREPLACE and EEXIST behavior. The kernel/filesystem must support the flag; EOPNOTSUPP remains fail-closed.

## Pinned-directory fallback implementation (2026-12-22)

- Replaced pathname/glob-based stale snapshot-temp cleanup on OpenBSD, NetBSD, DragonFly, AIX, and Solaris with descriptor-relative enumeration, `openat(O_NOFOLLOW|O_NONBLOCK)`, inode/single-link verification, and `unlinkat`.
- This prevents parent-directory path replacement from redirecting cleanup and rejects a replacement installed after enumeration. It does **not** make the final component identity-conditional: a replacement can still race between the opened-file identity check and `unlinkat`. The implementation and tests deliberately do not claim to eliminate that race.
- Directory sync is performed after successful mutation, and also on a clean pass so a retry can persist a prior cleanup whose directory sync failed.
- Added two grouped tests in `host_argument_transaction_registry_wal_unix_fallback_test.go`: verified orphan removal and preservation of a replacement installed after enumeration.
- Runtime/native validation remains pending; these targets are not represented by the currently queued Ubuntu/macOS/Windows jobs.

## CI checkpoint

- Current `main` HEAD at inspection: `ca29983a9cfc5e59bf2308d158369a41d25025aa`.
- Latest push workflow run #28748 (ID `50933769168`) is queued. Test (Go 1.23), Windows native Automation (Go 1.23), and macOS Unix validation (Go 1.23) all have no assigned runner and no executed steps.
- Earlier runs #28747 and #28746 are also queued. No CI test, race, vet, Checkptr, or cross-build result is available; no pass is claimed.
- Continue source review while queued. Inspect logs and fix actual source/build failures when runners start; do not classify queue delay as a code failure.

## Latest implementation checkpoint

- Added `TestFreeBSDWALSnapshotQuarantineCollisionExhaustionPreservesEntry` to the existing FreeBSD WAL test file. The injected rename primitive returns `EEXIST` on every call; the test checks exactly eight attempts, `removed == false`, and preservation of the original inode and bytes.
- Initial test commit: `a5cfbb49e3d28f9fce297b1ab76297dc44a77229`; assertion correction: `5296b8baf91ad7bf26e346d1bb5c7e191ceb3e7f`; additional syscall-failure coverage: `37d19ab397c554357b342687f03f2bf55b8a9876`.
- This regression is source-added but not yet runtime-validated: the GitHub Actions runners have remained queued in the observed snapshots.

## Progress

Audit slice: **complete (4/4 inspection checks)**.
FreeBSD quarantine regression coverage: **implemented (5 targeted tests added across this audit slice; runtime validation pending)**.
Cross-platform portability implementation: **pending (0%); documented-interface audit completed for five targets, with no safe no-replace primitive identified**.
Runtime validation: **pending (0%)**.

- Follow-up correctness fix: rewind the retained directory descriptor to offset zero before each `ReadDir(-1)` pass. Go documents that subsequent `File.ReadDir` calls return later entries, so without rewinding a reused descriptor a second cleanup pass could miss newly-created stale temps. Added a regression that performs two cleanup passes through the same descriptor.
