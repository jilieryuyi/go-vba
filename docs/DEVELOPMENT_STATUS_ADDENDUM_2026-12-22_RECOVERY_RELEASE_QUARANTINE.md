# 2026-12-22 — Recovery Lease Release quarantine and durability continuation

## Plan checkpoint

- [x] Re-read the current `fileHostArgumentTransactionMutationBatchRecoveryLease.Release` state machine and its caller contract.
- [x] Confirm Release serializes through the operation gate, validates the pinned recovery root, compares the active marker bytes with the acquired lease record, and delegates identity-bound removal to `removeRecoveryEntryAtRoot`.
- [x] Confirm `removalPending` is set only after the removal helper succeeds; a directory-sync failure after removal remains retryable, and a retry with the marker absent performs the outstanding sync before marking the lease released.
- [x] Confirm the existing Linux same-content replacement regression exercises the removal helper's pre-quarantine interleaving and proves the replacement and original inode are preserved.
- [ ] Add an invocation-scoped Release-level seam and grouped end-to-end regression for a post-quarantine failure plus restore-name collision. Assert the returned error retains both causes, the replacement remains untouched, and the original marker remains available under its quarantine name. Keep the test in the existing recovery platform test file.
- [x] Reuse and verify the existing `TestFileMutationBatchRecoveryLeaseReleaseRetriesAfterDirectorySyncFailure` in `host_argument_test.go`: first Release returns the injected sync error after unlink, second Release performs exactly one retry sync while the marker is absent, and subsequent Release is idempotent. No duplicate test was added.
- [ ] Add Release-level quarantine restoration-failure coverage with an invocation-scoped seam. Keep this distinct from the already-covered directory-sync retry path.
- [ ] Continue the cross-platform temp-cleanup identity audit: trace every cleanup caller, carry validated entry identity into deletion where supported, and explicitly retain documented pathname race limits on portable Unix.
- [ ] Run focused recovery/WAL tests, full Linux tests, race, vet, Checkptr, Windows native Automation, macOS Unix validation, and supported cross-builds on actual runners.

## Source-level findings

The Release path currently distinguishes three states: active marker, marker removed but directory durability pending, and fully released. A failed removal does not advance the lease state. A successful unlink followed by a failed directory sync sets `removalPending`, so the retry can safely sync the same root even though the active marker is absent. This is an important invariant to preserve while adding failure injection.

The Linux helper-level regression `TestRecoveryLeaseMarkerQuarantinePreservesSameContentReplacement` covers a same-content inode replacement at the pre-quarantine boundary. The shared test `TestFileMutationBatchRecoveryLeaseReleaseRetriesAfterDirectorySyncFailure` already covers the post-unlink durability retry, so that work is not a new gap. The remaining gap is specifically the integration between quarantine restoration failure, the lease object's retry state, and error aggregation through `Release`. Do not weaken fail-closed behavior or automatically delete a replacement marker to make the retry pass.

## CI evidence

- Source baseline inspected: `5a6edb11a9dc7ce4a4663ec6b4185c7c3a7bab8f`.
- Documentation commits: `94f9f169` (this addendum) and `a7709a55` (README link).
- Push workflow run #28537 (ID `50918051826`) is associated with the addendum commit.
- Jobs: Linux Go 1.23 test, Windows native Automation Go 1.23, and macOS Unix validation Go 1.23. All three remain queued with no steps and no logs at the latest check.
- No test, race, vet, Checkptr, or native-platform pass is claimed. No executable diagnostics are available to fix yet; continue source/test development and inspect this run again when runners allocate.

## File organization

No new test file was added. Keep Recovery Lease regressions with the existing recovery tests in `host_argument_platform_linux_test.go` and shared host-argument tests in `host_argument_test.go`.

## 2026-12-22 continuation — coverage de-duplication

- Rechecked the actual shared test body rather than relying on the prior checklist: `TestFileMutationBatchRecoveryLeaseReleaseRetriesAfterDirectorySyncFailure` already verifies the unlink-then-sync-failure state, retry sync count, and idempotent repeated Release. The plan now marks this existing coverage complete instead of creating a duplicate test.
- The unresolved work is narrowed to Release-level quarantine restore-collision/error aggregation. Existing Linux quarantine coverage remains helper-level only.
- Rechecked run #28537: all three jobs still queued; no runner logs or test failures are available. Development remains active; no validation pass is claimed.


## 2026-12-22 continuation — Release-level quarantine restore collision

- Added a package-private per-lease removal seam to the Recovery Lease object. Production instances leave it nil and continue to call the platform's identity-bound remover; tests can inject one invocation without process-global mutable hooks.
- Added `TestRecoveryLeaseReleasePreservesQuarantineAfterRestoreCollision` to the existing Linux host-argument platform test file. It acquires a real lease, drives its public `Release()`, injects a failure after quarantine while creating a replacement at the active name, then verifies `errors.Is` finds both the injected failure and `syscall.EEXIST`, the replacement bytes are untouched, and the original marker bytes remain at the quarantine name.
- The existing shared `TestFileMutationBatchRecoveryLeaseReleaseRetriesAfterDirectorySyncFailure` already covers post-unlink directory-sync retry and idempotence; no duplicate test was added.
- Commits: `f5ff51b2` (per-lease test seam), `f4ee4944` (Release-level Linux regression), `22cdd1bc` (plan status).
- CI: no push run was returned for the test commit at the time of inspection. Previous run #28539 (ID `50918212574`) remains the latest observed workflow for the preceding documentation commit; inspect its jobs and the new test commit's checks again. No runtime pass is claimed because this GitHub-only workflow has no local Go execution.
- Progress: Release-level restore-collision/error-aggregation test implemented and recorded; cross-platform runner validation and temp-cleanup identity remediation remain open.


## CI follow-up — 2026-12-22

- Push run #28541 (ID `50918418508`) is associated with the Release-level regression commit `f4ee4944`; its Linux Go test, Windows native Automation, and macOS Unix jobs are all still queued with no steps/logs.
- Push run #28542 (ID `50918462595`) is associated with the development-plan update `22cdd1bc`; all three jobs are likewise queued with no steps/logs.
- Follow-up test cleanup commit `873251b8` removes a brittle exact directory-entry-count assertion; the test instead directly verifies both required marker contents. No workflow run was returned for that follow-up commit at inspection time.
- Therefore no compile/test/race/vet/native-platform result is claimed. Continue development and revisit the queued runs; fix any concrete CI failure once logs exist.


## 2026-12-22 continuation — Recovery temp cleanup identity remediation

- Source audit found a concrete Linux cleanup gap: the routine opened and inspected a matching temp through the pinned directory, closed the descriptor, then performed name-only `Unlinkat`. A replacement between inspection and unlink could be removed.
- Linux cleanup now captures the inspected `FileInfo` and delegates the actual removal to the shared atomic quarantine helper, which verifies the expected inode and restores rather than deleting a replacement. The directory identity comes from the pinned directory handle.
- Added `TestRecoveryTempCleanupPreservesSameContentReplacement` to the existing Linux test group. It proves a same-content, distinct-inode replacement survives and the original inspected inode remains preserved.
- Generic Unix fallback now opens candidates with `O_NONBLOCK`, checks opened-handle identity against the initial `Lstat`, revalidates the root and pathname identity, then removes. Its final pathname check-to-remove race remains and is explicitly documented; no race-free claim is made.
- Added one build-tagged fallback test file (`!linux && !windows`) because the fallback implementation is excluded from Linux/Windows builds; it checks that a same-content replacement with a different inode is not removed.
- Commits: `d0206ee8` (Linux cleanup identity binding), `78341a51` (Linux regression), `6c4ef439` and `b1a20b9b` (generic Unix best-effort identity/root revalidation), `9e7660b5` (fallback regression), `b98d9fc8` (plan update).
- CI: run #28546 (ID `50918738600`) for the Linux cleanup change, #28548 (`50918850962`) for generic fallback changes, #28549 (`50918867335`) for error handling, and #28550 (`50918898080`) for the fallback test are queued. Jobs have no runner steps/logs yet. No runtime pass is claimed.
- Progress: Linux marker and temp cleanup use identity-bound quarantine; Windows remains handle-bound; generic Unix is best-effort with an explicit residual pathname race. Runtime validation remains open.


## 2026-12-22 continuation — Enumeration-to-open replacement race

- A follow-up caller-level audit found that the first identity-binding change still captured the candidate inode only after opening it. A same-name replacement installed after directory enumeration but before that open could therefore be mistaken for the enumerated orphan.
- Linux cleanup now captures candidate identity by opening each matching name relative to the pinned directory before the enumeration hook, then compares the later opened file with that saved identity before passing it to the identity-bound quarantine remover.
- Added `TestRecoveryTempCleanupRejectsReplacementAfterEnumeration` to the existing Linux platform test file. It replaces a same-content temp after enumeration and verifies the replacement survives while the original enumerated inode remains at its displaced path.
- Windows cleanup now captures each candidate's identity before the enumeration hook, compares it with the subsequently opened handle, and deletes only through that verified handle.
- Added `TestWindowsRecoveryTempCleanupRejectsReplacementAfterEnumeration` to the existing Windows platform test file.
- The prior same-content pre-quarantine tests remain in place; these new tests exercise the earlier enumeration-to-open boundary rather than duplicating those checks.
- Commits: `0f01116c` (Linux enumeration identity), `999ff8c6` (Linux caller-level regression), `1d68c3a4` (Windows enumeration identity), `9975dbfb` (Windows caller-level regression), `6ec5b476` (plan update).
- CI: runs #28553 (`50919277531`), #28554 (`50919298238`), #28555 (`50919329512`), and #28556 (`50919350595`) are queued; each has Linux Go tests, Windows native Automation, and macOS Unix validation queued without runner steps or logs. No runtime pass is claimed.
- Remaining: generic Unix final pathname check-to-remove race is documented and cannot be fully closed with the portable pathname-only fallback; cross-platform runtime validation remains pending.


## CI follow-up — enumeration identity changes

- The workflow definition confirms three independent jobs: Linux Go tests/race/vet plus Windows amd64/arm64, AIX ppc64, and Solaris amd64 cross-compilation; native Windows tests/vet/Checkptr; and macOS Unix race/vet validation.
- Runs #28553 (`50919277531`), #28554 (`50919298238`), #28555 (`50919329512`), and #28556 (`50919350595`) were rechecked; all Linux, Windows, and macOS jobs remain queued with `steps: null` and no logs.
- The documentation update commit `923e041c` has run #28558 (`50919456128`), also queued at inspection time.
- No job has started, so no formatting, test, race, vet, Checkptr, or cross-compile result can yet be reported. The queued workflow is retained rather than cancelled; continue source work while waiting for runners.


## 2026-12-22 continuation — Generic Unix enumeration identity

- The fallback path had the same earlier boundary: it enumerated names, then called `Lstat` while processing each entry. A replacement installed between enumeration and that later stat could be accepted as the enumerated orphan.
- The fallback now captures `DirEntry.Info` immediately after enumeration, then compares that identity with a nonblocking opened handle and revalidates the root and final path before removal.
- Added `TestRecoveryTempFallbackCleanupRejectsReplacementAfterEnumeration` to the existing `!linux && !windows` test file. It replaces a same-content entry after enumeration and verifies the replacement and original inode remain intact.
- Commits: `7d71e0b6` (fallback enumeration identity), `4a8b2f66` (caller-level fallback regression), `ad59f5ab` (plan update).
- This narrows the fallback's replacement window but does not eliminate the final pathname check-to-remove race; the portable fallback is still not race-free.


## CI follow-up — Generic Unix enumeration identity

- Runs #28560 (`50919541467`) for the fallback source change, #28561 (`50919561054`) for its regression test, and #28562 (`50919607782`) for the plan update are queued.
- Run #28562's Linux Go test, Windows native Automation, and macOS Unix validation jobs are all queued with no steps/logs. The earlier #28560 and #28561 runs were likewise reported queued when created.
- No validation result is claimed until runners execute and publish logs.


## 2026-12-22 continuation — Windows pinned-directory enumeration identity

- A deeper Windows source audit found that `DirEntry.Info` is not the strongest identity capture for a cleanup routine whose security boundary is a pinned directory handle. It can rely on path-based metadata lookup rather than the same relative-open primitive used by deletion.
- The enumeration pass now opens each matching candidate relative to the pinned Windows directory handle using `openHostArgumentTransactionStoreEntryForCleanupAt`, which uses `NtCreateFile` with `RootDirectory` and `FILE_OPEN_REPARSE_POINT`. It captures handle-backed file identity, explicitly rejects directory/reparse attributes and non-regular entries, and propagates both inspection and close failures.
- The later deletion pass still opens the name relative to the pinned directory, compares its file identity with the captured identity, and only then applies delete disposition through that verified handle.
- This avoids trusting a path-based `DirEntry.Info` result as the identity anchor. Existing `TestWindowsRecoveryTempCleanupRejectsReplacementAfterEnumeration` exercises same-content replacement between the two relative opens.
- Commit: `dd56c73c`; plan clarification: `ffad6094`.
- CI run #28565 (`50919859408`) is queued for the Windows identity-capture change; run #28566 will cover the plan update. The previous #28564 jobs remain queued without runner steps/logs.
- No runtime validation is claimed. The Generic Unix final pathname check-to-remove race remains explicitly open.


## CI follow-up — pinned Windows enumeration identity

- Run #28565 (`50919859408`) for the Windows source change is queued; its Linux Go test, Windows native Automation, and macOS Unix validation jobs are all queued with no steps/logs.
- The plan update commit `ffad6094` triggered run #28566 (`50919934212`), and this addendum update triggered run #28567 (`50919953911`); both were queued at inspection time.
- No runner-backed validation is available yet. Continue monitoring the queued jobs; do not interpret queue state as a pass or failure.


- Final Windows review also validates each matching name before the enumeration pass opens it relative to the pinned directory handle; malformed names are retained as explicit inspection errors rather than passed to the native open routine. Commit: `51507404`.
- The new source commit's workflow association was not yet visible at inspection time. Existing runs #28565–#28567 remain queued; #28566's three jobs have no runner steps or logs.


## 2026-12-22 continuation — Recovery-temp syscall portability

- Source-level GOOS review found that `host_argument_transaction_recovery_temp_cleanup_fallback.go` is selected for `js` and `wasip1` by its `!linux && !windows` build tag, but Go 1.23's syscall packages for those targets do not define `syscall.O_NONBLOCK`. A focused local compile probe reproduced the undefined symbol on both targets.
- Replaced the direct constant reference with `recoveryTempOpenNonblockFlag`. Native target builds select `syscall.O_NONBLOCK`; js/wasip1 select zero because their syscall packages do not expose the POSIX flag. This preserves nonblocking protection on native Unix while avoiding a compile-time failure on wasm targets.
- Added two small build-tagged constant files; no test file was added. An isolated Go 1.23 package using the exact build-selected constant definitions and `os.O_RDONLY` compiled for linux/amd64, windows/amd64, darwin/arm64, freebsd/amd64, aix/ppc64, solaris/amd64, js/wasm, wasip1/wasm, and plan9/amd64. This is a targeted constant/build-tag probe, not a full repository cross-build.
- Commits: `364d4861` (fallback uses build-selected flag), `1bd8afc7` (native flag), `6b1867f9` (wasm flag), `fc28498c` (clarified wasm scope), `9edb1e53` (plan).
- CI runs #28571 (`50920492659`), #28572 (`50920500490`), #28573 (`50920507055`), and #28574 (`50920525017`) were queued at inspection time. Full repository CI is still required.
- Remaining question: verify whether WASI/JS filesystem adapters can represent FIFO entries. The zero flag fixes compilation but does not claim Unix-style nonblocking FIFO protection on those runtimes.


## 2026-12-22 continuation — Native Unix FIFO nonblocking regression

- Added `TestRecoveryTempFallbackRejectsFIFOWithoutBlocking` to the existing `host_argument_platform_unix_test.go` (no new test file). On non-Linux Unix, it creates a FIFO at a recovery-temp candidate path, calls the generic fallback removal helper, requires a prompt rejection, and verifies the FIFO remains present. Linux is skipped because it uses its separate descriptor-relative cleanup path.
- The test specifically protects the native `syscall.O_NONBLOCK` selection from being accidentally removed: opening a FIFO read-only without that flag could otherwise block during identity inspection.
- Source/test commit: `780e9e71`. Plan update: `2b9706f3`.
- Runtime test and cross-platform compilation remain pending the queued GitHub Actions runners.


## 2026-12-22 continuation — FIFO replacement race test tightened

- Refined `TestRecoveryTempFallbackRejectsFIFOWithoutBlocking`: it now captures a regular file's identity, removes that name, publishes a FIFO at the same path, then calls `removeRecoveryTempPathWithIdentity` with the original regular-file identity. The test requires prompt rejection and verifies the replacement FIFO remains. This directly exercises the nonblocking open against a raced FIFO rather than passing a FIFO identity as the expected entry.
- Test commit: `cf9c3ab9`; plan commit: `848e637b`.
- CI run #28577 (`50920923949`) remained queued at the latest check; no test result or runner log is available yet.


## 2026-12-22 continuation — Windows disposition and Linux quarantine review

- Reviewed Windows `FileDispositionInformation` deletion through an already-open handle. The production orphan cleanup obtains DELETE access through the pinned directory, rejects directory/reparse entries, and aggregates unlink and close errors. The existing grouped Windows regression covers insufficient DELETE access followed by successful retry through the production access mask; no source change was justified by this review.
- Reviewed Linux WAL/recovery lease marker removal and its tests. The protocol validates pinned directory identity and owner/mode policy, checks regular-file identity and single-link status, atomically quarantines with `RENAME_NOREPLACE`, verifies the quarantined inode, restores on mismatch, and preserves directory-sync retry behavior.
- Explicit residual trust boundary remains: same-effective-UID processes and ACL-based grants able to mutate the owner-controlled directory are trusted; final unlink is not conditional on inode identity at the kernel syscall boundary.
- Source-level audit found no additional defect warranting a code change. Windows/Linux runtime validation remains pending because Run #28580 (`50921103881`) has all three jobs queued and no logs.
- Plan update commit: `de4d21c27de6dc2c4efd522eb9bc819fed9635af`.


## 2026-12-22 continuation — JavaScript/WASI target build coverage

- [x] Re-audit the generic recovery-temp cleanup fallback and its build-selected nonblocking flag. Native Unix retains `O_NONBLOCK`; js/wasip1 intentionally compile with the portable zero flag because those syscall packages do not expose the POSIX constant.
- [x] Identify the validation gap: prior isolated constant/build-tag probes covered js/wasm and wasip1/wasm, but the repository CI did not compile the complete module graph for either target.
- [x] Extend the existing Linux Go validation job with separate `GOOS=js GOARCH=wasm` and `GOOS=wasip1 GOARCH=wasm` `go test -exec=/bin/true` cross-compilation stages. Both stages are independent, continue-on-error so later diagnostics still run, produce dedicated logs/artifacts, and are included in final CI enforcement.
- [ ] Verify both new targets compile in an actual runner; fix any platform-specific compile errors rather than weakening the checks.
- [ ] Re-run full Linux tests, race, vet, Windows native Automation/Checkptr, macOS Unix validation, and supported cross-builds on assigned runners.
- CI blocker: Issue #10 remains open. Before this workflow update, HEAD `a8fb3ea547a3f06d6f1af0b1f3f94f67007e37b5` had push run #28680 (ID `50928718398`) queued; Linux, Windows, and macOS jobs had `steps=null` and no logs. This is runner-allocation blockage, not a source/test failure. Inspect the workflow run created by this change; no validation pass is claimed.
- File organization: no new test files or workflow files; reuse the existing CI job and the recovery-temp grouped tests.


## 2026-12-22 continuation — Recovery marker JSON key-alias ambiguity

- [x] Audit strict recovery lease marker decoding against Go `encoding/json` field matching semantics.
- [x] Found a validation gap: duplicate detection used exact decoded key strings, while the subsequent struct decoder accepts case-insensitive field-name matches. A marker containing both `"epoch"` and `"EPOCH"` (or a mixed-case / escaped alias) could therefore bypass the duplicate check and let the later value override the earlier ownership field.
- [x] Change duplicate-key tracking to use `strings.EqualFold`, matching the Unicode-aware case-folding behavior used by `encoding/json` struct field matching. Escaped JSON field names are decoded by `Decoder.Token` before comparison.
- [x] Expand the existing grouped `TestFileRecoveryLeaseValidatorRejectsDuplicateMarkerFields` cases to cover exact duplicates, uppercase aliases, mixed-case aliases, and an escaped uppercase alias. No new test file was added.
- [ ] Verify formatting, focused recovery lease tests, full Linux tests/race/vet, Windows Checkptr/native tests, macOS validation, and cross-builds on actual CI runners.
- Source commits: `153de0d8` (initial guard), `82088733` (case-fold import), `78f29134` (Unicode-aware comparison), `06697c90` and `0ade8b69` (test fixture corrections), `fc7e7697` (valid operation identifiers), `b189cd75` (import ordering).
- Validation: no local Go test execution is claimed in this GitHub-only editing pass. Run #28681 / #28682 were queued at last observation; inspect the workflow associated with the latest source/test commits and distinguish runner-allocation failures from actual Go failures.
- File organization: source change remains in the existing lease implementation file; regressions remain grouped in `host_argument_test.go`.


## CI follow-up — Recovery marker key-alias hardening

- The source change is associated with push run #28690 (ID `50929632092`). Its Linux Go test, Windows native Automation, and macOS Unix validation jobs are all still queued with `steps=null` and no logs.
- Earlier runs #28688 and #28689 were also queued when checked. This is consistent with the pre-existing runner-allocation blocker tracked by Issue #10; it is not evidence of a Go test failure or pass.
- The expanded grouped test was normalized with gofmt-style formatting before commit. The implementation imports are sorted. Actual repository-wide `gofmt -l`, test, race, vet, Checkptr, and cross-target execution still require an assigned runner.
- Latest test formatting commit: `c1ed9c26`. Keep the validation checklist open until a runner executes the checks and produces logs.


## 2026-12-22 continuation — WAL/snapshot JSON case-alias hardening

- [x] Extend the JSON ambiguity audit from Recovery Lease markers to the shared WAL event/snapshot decoder.
- [x] Found the same parser differential in `validateUniqueWALSnapshotJSONKeys`: it rejected byte-identical duplicate object keys at every nesting level, but the following `encoding/json` struct decode treats field names case-insensitively. Aliases such as `version` / `VERSION` or `last_sequence` / `Last_Sequence` could pass the preflight duplicate scan and still target the same struct field.
- [x] Change the recursive scanner to reject `strings.EqualFold` aliases at every object nesting level. This also catches escaped aliases after `json.Decoder.Token` has decoded their key text.
- [x] Extend the existing grouped WAL duplicate-snapshot JSON test cases with top-level case aliases, nested mixed-case aliases, and escaped nested aliases. Keep tests in `host_argument_test.go`; no new files.
- [ ] Run focused WAL decoder/replay/snapshot tests, `gofmt -l`, full Linux tests/race/vet, Windows Checkptr/native Automation, macOS validation, and JS/WASI cross-compiles on actual runners.
- Source commits: `59da5863` (case-fold duplicate scanner), `e4467330` (alias regression cases), `b823892b` and `8a634d20` (escaped-key fixture corrections).
- CI: Issue #10 remains open. The most recently observed prior run #28690 (ID `50929632092`) still had all three jobs queued with `steps=null` and no logs. New commits have not yet produced a visible workflow-run record at the time of this update; re-check Actions and do not treat the queue as a test result.
- File organization: modified the existing WAL checkpoint decoder and grouped WAL tests only.


## CI follow-up — WAL/snapshot JSON key-alias hardening

- Push run #28697 (ID `50930101084`) was created for the latest test fixture correction. Linux Go 1.23, Windows native Automation, and macOS Unix validation jobs are all still `queued`; the Jobs API reports `steps=null` and `logs_url=null`.
- Earlier run #28694 (ID `50930010624`) was also queued. No Go compiler or test process has executed, so this does not establish pass/fail for the source change.
- Issue #10 remains the tracked runner-allocation blocker. Continue source-level work while preserving all CI gates; do not mark the verification checklist complete until real runner logs exist.
- Latest source/test commits: `59da5863`, `e4467330`, `b823892b`, `8a634d20`; plan update: `4e259d24`.


## 2026-12-22 continuation — stale WAL snapshot-temp hard-link regression

- [x] Audited platform-specific stale snapshot-temp cleanup paths: Linux uses descriptor-relative quarantine and identity/link-count checks; Windows deletes through an opened handle and validates reparse/link metadata; the generic Unix pathname fallback still has an explicitly documented same-directory replacement window; directory fsync is explicitly unsupported on non-Unix builds.
- [x] Added a grouped regression in `host_argument_test.go` that creates a stale snapshot temp with a second hard-link name, requires cleanup to fail closed where the platform exposes link-count validation, and verifies both names still reference unchanged content. The test skips only when hard links or the platform link-count guard are unavailable.
- [ ] Continue reducing the Darwin/BSD/AIX/Solaris pathname-cleanup fallback race without weakening fail-closed behavior. Do not claim equivalent handle-bound deletion on these targets until the platform-specific implementation and deterministic replacement tests exist.
- [ ] Execute the new regression and the full platform matrix on actual CI runners.
- CI observation: run #28699 (ID `50930155737`) is still queued; its macOS, Windows, and Linux jobs have `steps=null` and no logs. Issue #10 remains open; this is a runner-allocation blocker, not a test result.
- Test commit: `68b0d545`. No new test file was created.


## 2026-12-22 continuation — hard-link regression must not silently skip

- [x] Tightened `TestCleanupStaleWALSnapshotTempsRejectsHardLinkAlias`: after the filesystem successfully creates the second hard link, the test now requires `verifyHostArgumentTransactionWALSingleLink` to reject it. Removed the previous broad skip on any link-count error, which could hide a regression or an unexpected platform metadata failure.
- [x] The test still verifies cleanup returns an error and both hard-link names retain the original payload.
- [ ] Continue the platform cleanup audit. The current Darwin/BSD/AIX/Solaris stale-temp cleanup uses pathname `os.Remove` after handle validation; this residual check-to-unlink race is documented and not yet fixed. Do not silently upgrade the platform security claim.
- CI: no workflow run was returned for commit `409735f5` at the time of the check. The prior #28699 run remains queued without runner logs; Issue #10 remains open.
- Test commit: `409735f5`. Existing grouped test file only.


## 2026-12-22 continuation — Darwin WAL snapshot-temp cleanup hardening

- [x] Removed Darwin from the generic Unix pathname-cleanup fallback build constraint and added a Darwin-specific cleanup implementation using the already-supported `unix.RenameatxNp(..., RENAME_EXCL)`, pinned directory FD, no-follow child open, inode identity check, single-link check, and directory sync.
- [x] The Darwin cleanup captures each candidate identity before the enumeration hook, atomically quarantines the entry without replacing a pre-existing quarantine name, revalidates the quarantined inode, and restores it with no-replace semantics if validation or the post-quarantine hook fails.
- [x] Added focused Darwin-only tests in the existing `host_argument_transaction_recovery_temp_cleanup_darwin_test.go`: verified orphan removal, replacement after enumeration, and replacement at the quarantine name. No additional test file was created.
- [x] Tightened the cross-platform hard-link regression in `host_argument_test.go` so successful hard-link creation must be rejected by the production link-count guard rather than silently skipped.
- [ ] Run Darwin Go tests and the full platform matrix on actual runners. Review the remaining FreeBSD/OpenBSD/NetBSD/DragonFly/AIX/Solaris pathname fallback separately; no security-equivalence claim is made for those targets yet.
- Implementation commits: `8be58006` (narrow fallback build tags), `e17a05a6` (initial Darwin cleanup), `878a4383` (file-scope helper correction), `50560341` / `12499edb` / `243f3ef6` (Darwin race and success tests); earlier hard-link regression correction: `409735f5`.
- CI: no workflow run returned for the latest commits at the time of the check. The previous #28699 run was queued with no runner logs; Issue #10 remains the CI allocation blocker. Do not mark validation complete without a real Darwin runner execution.


## 2026-12-22 continuation — FreeBSD WAL snapshot-temp quarantine

- [x] Added a FreeBSD-specific WAL snapshot-temp cleanup implementation. On FreeBSD 15.1+ it uses the existing version-gated `renameat2(RENAME_NOREPLACE)` wrapper to move each enumerated candidate to a random same-directory quarantine name, then opens it with `O_NOFOLLOW`, verifies the captured inode identity and single-link property, and unlinks only the quarantined entry.
- [x] The implementation revalidates the WAL path after enumeration and after quarantine, restores a rejected quarantine with no-replace semantics, and syncs the pinned directory after cleanup mutations.
- [x] FreeBSD releases older than 15.1 retain the explicitly documented pathname fallback; the new atomic path is not claimed on those kernels.
- [x] Added tests to the existing `host_argument_transaction_registry_wal_freebsd_test.go` for verified orphan removal, replacement after enumeration, and replacement at the quarantine name. No new test file.
- [ ] Execute the FreeBSD 15.1+ tests on an actual runner and continue the OpenBSD/NetBSD/DragonFly/AIX/Solaris audit.
- Implementation commits: `3abc5ae4` (FreeBSD implementation), `6b4c3c46` (FreeBSD regression tests).
- CI: validation remains pending until an actual FreeBSD runner executes; do not infer a pass from source commits.


- [x] Added a FreeBSD hard-link-alias regression to the existing platform test file. The cleanup must reject a two-link inode and preserve both names and their payload.
- CI configuration already cross-compiles FreeBSD amd64/arm64 test binaries in the macOS validation job; this is compile coverage only, not runtime validation of the FreeBSD 15.1+ syscall path.
- Latest FreeBSD follow-up test commit: `d37befa5`.


## 2026-12-22 continuation — FreeBSD cleanup build selection correction

- [x] Corrected the generic WAL snapshot cleanup fallback build constraint to exclude FreeBSD. The FreeBSD-specific cleanupStaleWALSnapshotTempsAtDirectory implementation and the generic fallback previously both matched FreeBSD, which would produce a duplicate Go declaration when compiling that target.
- [x] The fallback remains selected only for OpenBSD, NetBSD, DragonFly, AIX, and Solaris; Darwin and FreeBSD now each select their platform-specific implementation.
- [ ] Verify the complete FreeBSD/BSD/AIX/Solaris cross-platform build matrix on CI. No local full-repository test or cross-compile is claimed.
- Correction commit: c01ec95c.


## 2026-12-22 continuation — remaining BSD/AIX/Solaris primitive audit

- [x] Inspected the pinned `golang.org/x/sys v0.28.0` generated syscall surface for OpenBSD, NetBSD, and DragonFly. It exposes descriptor-relative `Renameat`, but no exposed no-replace/atomic-exchange rename primitive in the inspected OpenBSD and NetBSD syscall files; ordinary `Renameat` may replace the destination and is not a safe substitute for exclusive quarantine.
- [x] Kept OpenBSD, NetBSD, and DragonFly on the explicitly documented conservative pathname-cleanup fallback rather than introducing a guessed syscall number or unsafe ordinary rename. A future platform-specific implementation requires a supported no-replace primitive and target-runner coverage.
- [x] Confirmed AIX/Solaris have their own descriptor-relative open and ownership/mode checks, but their stale snapshot cleanup still uses the generic pathname fallback. Extended ACL policy and an atomic per-entry quarantine primitive remain unresolved.
- [ ] Research platform-native no-replace rename semantics and ACL behavior for OpenBSD, NetBSD, DragonFly, AIX, and Solaris; implement only with verified ABI/build coverage and grouped regression tests.
- [ ] Obtain actual macOS, FreeBSD, Linux, and Windows CI runner execution. Run #28718 remains queued with no runner logs/steps; cross-compilation configuration is not a runtime pass.


## 2026-12-22 continuation — FreeBSD unsupported-filesystem fail-closed regression

- [x] Added an invocation-scoped rename primitive seam to FreeBSD WAL snapshot-temp quarantine so filesystem capability errors can be tested without weakening the production `renameat2(AT_RENAME_NOREPLACE)` path.
- [x] Added a regression to the existing `host_argument_transaction_registry_wal_freebsd_test.go` that injects `EOPNOTSUPP` and asserts the original temp's inode and payload remain unchanged. The implementation returns the error rather than falling back to a racy unlink.
- [ ] Execute this regression and the FreeBSD 15.1+ runtime suite on a real FreeBSD runner; repository CI still has no assigned runners/logs.
- Implementation/test commits: `5b51bc00`, `a02a50f6`, `57b4b9e1`.


## 2026-12-22 continuation — FreeBSD quarantine restore-collision preservation

- [x] Added a grouped regression in `host_argument_transaction_registry_wal_freebsd_test.go` for the failure path where validation aborts after quarantine and a replacement appears at the original filename before restoration.
- [x] Injected `EEXIST` from the no-replace restore operation and asserted both objects remain intact: the replacement remains at the original path, while the original inode and payload remain in the quarantine name. This documents the intentional fail-closed behavior: a failed restore may leave a recoverable quarantine artifact rather than overwrite a concurrent file.
- [ ] Run the regression on FreeBSD 15.1+ and verify directory-sync behavior on a real target filesystem; no local or CI runtime pass is claimed.
- Regression commits: `4ffc41be`, `bf419e99`, `67d1cc3b`.


## 2026-12-22 continuation — Unix WAL cleanup stream and AIX directory-sync correction

- Reconciled the recent source sequence on `main`: `490ba23c` rewinds were superseded by `378e6806`, which opens a fresh directory stream relative to the pinned descriptor for each cleanup pass; `96548072` adds the grouped repeated-scan regression.
- AIX directory sync after stale snapshot-temp cleanup was producing unsupported EBADF/EINVAL behavior. `994d45e4` now skips that directory sync on AIX; this preserves cleanup success but explicitly does **not** claim crash-durable directory-entry removal on AIX. Documentation follow-ups `fbb69c39` and `b03b8bb8` clarify the limitation.
- Existing tests in `host_argument_transaction_registry_wal_unix_fallback_test.go` already group success, replacement-after-enumeration, and repeated-scan coverage across the fallback build targets; no new test file was added.
- CI: latest main run #28761 (ID `50934881423`) for HEAD `b03b8bb8e47592ad6ab120427d8322179f6f4003` is queued. Its runner-backed stages have not yet produced logs/results; do not report tests, race, vet, or cross-build as passed.
- Next: audit AIX/Solaris WAL marker and snapshot publication durability separately from temp cleanup; obtain native AIX/Solaris execution where possible, and continue monitoring the Linux/Windows/macOS jobs for concrete failures.


## 2026-12-22 continuation — AIX WAL directory-sync capability consistency

- Follow-up call-graph audit found the stale-temp cleanup fix was not sufficient: checkpoint publication and WAL writer-lease acquire/release still used the shared Unix directory-sync capability, which reported AIX as supported and could call `Sync` on the retained read-only directory handle.
- Fixed `host_argument_transaction_registry_wal_dirsync_unix.go`: AIX now treats `syncWALSnapshotDirectory` as an explicit no-op and reports `walSnapshotDirectorySyncSupported() == false`. This makes checkpoint publication and writer-lease cleanup follow the same declared capability boundary as stale-temp cleanup; file-content sync remains separate, while directory-entry crash durability is not guaranteed on AIX.
- Added `TestUnixFallbackWALDirectorySyncCapability` to the existing `host_argument_transaction_registry_wal_unix_fallback_test.go`. It checks that AIX bypasses the writer-lease directory-sync callback and that other Unix fallback targets retain the callback path. No test file added.
- Commits: `ea3ac1a1` (shared capability fix), `cae1aa3b` (grouped regression).
- Validation: GitHub Actions has not yet provided a native AIX runner; no AIX runtime result is claimed. Check the latest Linux/Windows/macOS workflow and AIX/Solaris cross-compilation once jobs start.


## 2026-12-22 continuation — Unix fallback WAL cleanup descriptor-relative inspection

- Found a deterministic fallback cleanup bug during source audit: entries were obtained from a directory descriptor wrapped with synthetic name `WAL directory scan`, then `DirEntry.Info()` attempted pathname `lstat` using that synthetic name. A minimal Go reproduction returned ENOENT for a real directory entry. Reopening by the configured directory pathname would have reintroduced a path-replacement race.
- Fixed commit `4aeb5fb4a7abc36b995ec0123a2c2e40d98efcb0`: inspect each candidate with `openat` relative to the pinned directory descriptor using `O_NOFOLLOW|O_NONBLOCK`, obtain metadata from the opened descriptor, and retain stat/close failures. This also avoids following symlinks and blocking on a raced FIFO.
- Reused the existing grouped tests in `host_argument_transaction_registry_wal_unix_fallback_test.go`; the successful orphan-removal and repeated-scan tests exercise the corrected path. No test file added.
- Validation: code path reproduced with a minimal local Go program; no native fallback-platform run has yet been observed. AIX/Solaris remain cross-compile-only in the current workflow.
