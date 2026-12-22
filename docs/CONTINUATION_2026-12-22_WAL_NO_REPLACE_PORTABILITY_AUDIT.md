# WAL no-replace cleanup portability audit — 2026-12-22

## Plan update

- [x] Re-read the current main-branch WAL cleanup implementations for BSD, AIX, and Solaris after the FreeBSD quarantine-collision regression.
- [x] Confirm the FreeBSD 15.1+ path uses descriptor-relative `renameat2(RENAME_NOREPLACE)`, bounded to eight collision retries, and fails closed on unsupported-filesystem errors.
- [x] Confirm the BSD shared implementation gates the atomic quarantine path by FreeBSD kernel release; older FreeBSD and OpenBSD/NetBSD/DragonFly use descriptor-relative unlink and retain an explicitly documented final-component race limitation.
- [x] Confirm AIX/Solaris use pinned-directory `openat` and identity/single-link checks, but do not expose an atomic no-replace quarantine path; the test hook is explicitly rejected rather than silently emulated.
- [ ] Identify and verify native no-replace rename primitives and minimum OS/kernel versions for OpenBSD, NetBSD, DragonFly, AIX, and Solaris. Do not use ordinary rename as a substitute: it may overwrite a concurrently-created destination.
- [x] Add deterministic FreeBSD WAL snapshot-quarantine tests to the existing `host_argument_transaction_registry_wal_freebsd_test.go`: collision exhaustion (`EEXIST`, exactly eight attempts), non-collision syscall failure (`EIO`, one attempt), missing-entry handling (`ENOENT`, no-op), successful restoration of the original inode/payload after a post-quarantine validation error, and preservation of the quarantined inode/payload when restoration itself fails. Existing coverage also verifies restoration failure does not overwrite a replacement at the original name.
- [ ] Add further deterministic collision/replacement/restore tests for any additional platform primitive once its availability is verified. Keep tests grouped; do not create per-case files.
- [ ] Where no safe primitive is available, preserve fail-closed behavior or explicitly retain/document the residual race rather than claiming atomic removal.
- [ ] Run focused tests, full Go tests, race, vet, Checkptr, and cross-builds on functioning native runners. Do not mark runtime validation complete from queued jobs.

## Audit findings

The current FreeBSD 15.1+ quarantine flow uses a no-replace rename before inspecting the quarantined inode and unlinking it. The retry budget is eight; repeated `EEXIST` returns an error without mutating the original entry. The regression is in `host_argument_transaction_registry_wal_freebsd_test.go`, alongside the other FreeBSD WAL cleanup tests.

The common BSD implementation deliberately limits the atomic path to FreeBSD releases for which the syscall is known to exist. The older FreeBSD and other BSD fallback still performs descriptor-relative unlink after checking the opened inode. That avoids path re-resolution and symlink following, but it does not eliminate the final-component replacement race between verification and unlink.

AIX/Solaris likewise pin and validate the directory descriptor and open the marker without following symlinks, but removal ends in `unlinkat`. The implementation rejects the pre-quarantine hook because it has no atomic quarantine primitive. No safe platform-specific no-replace rename API was established by this source inspection; this remains an audit item, not a completed portability claim.

## CI checkpoint

- Current `main` HEAD at inspection: `36c96522ea10cc692df3b11d50a897277fdd03f1`.
- Push workflow run #28737 (ID `50932858770`) is queued.
- Ubuntu Go test, native Windows Automation, and macOS Unix validation jobs are all queued with empty step lists and `runner_id=0`; no test process has run and no test/race/vet/cross-build pass is claimed.
- The preceding push run #28736 (ID `50932847038`) is also queued with no runner-backed steps.
- Continue source review and plan work while CI is queued. When jobs execute, inspect their logs and repair actual code/build failures without treating runner-allocation failures as source regressions.

## Latest implementation checkpoint

- Added `TestFreeBSDWALSnapshotQuarantineCollisionExhaustionPreservesEntry` to the existing FreeBSD WAL test file. The injected rename primitive returns `EEXIST` on every call; the test checks exactly eight attempts, `removed == false`, and preservation of the original inode and bytes.
- Initial test commit: `a5cfbb49e3d28f9fce297b1ab76297dc44a77229`; assertion correction: `5296b8baf91ad7bf26e346d1bb5c7e191ceb3e7f`; additional syscall-failure coverage: `37d19ab397c554357b342687f03f2bf55b8a9876`.
- This regression is source-added but not yet runtime-validated: the GitHub Actions runners have remained queued in the observed snapshots.

## Progress

Audit slice: **complete (4/4 inspection checks)**.
FreeBSD quarantine regression coverage: **implemented (5 targeted tests added across this audit slice; runtime validation pending)**.
Cross-platform portability implementation: **pending (0%)**.
Runtime validation: **pending (0%)**.
