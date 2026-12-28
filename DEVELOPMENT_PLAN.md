# Current execution queue (refreshed 2026-12-28)

This section is the single active checklist. Dated entries below are retained as historical evidence; repeated unchecked items in those entries do not create separate work items. Update this checklist when new user-reported test results arrive. Do not infer a pass from source inspection or CI.

## Environment gate

- [x] Remote default branch is `main`; all implementation and plan changes in this iteration are committed directly to `main`. The existing `test/gosub-three-level-loop-boundaries` branch was left untouched.
- [x] `go.mod` declares Go 1.26.
- [x] User-reported `git pull` output shows `origin/main` advanced from `047853314` to `c4a4fe2d5` and reports a fast-forward update, although the command exceeded the 50-second timeout. Treat the fetch/update as having made progress; do not blindly repeat pull or assume its final local status.
- [x] User reports `go version` passes with `go1.26.5 windows/amd64`; the required Go 1.26 toolchain is available in the user's Windows environment.
- [ ] Inspect the user's actual `git status` and current branch after the earlier timed-out pull before further local Git operations. The assistant execution container has no project checkout and cannot run the user's Windows tests.
- [ ] Re-run `go test ./... -json -timeout=300s` under the confirmed Go 1.26.5 Windows environment. User-reported run on 2026-12-28 exited 1 after the 5-minute Go test timeout: one stale-lease Release assertion contradicted the established stale-epoch contract and has been corrected in `6670fe9`; the next test was only just starting when the global timeout fired, so it is not yet evidence of an isolated deadlock.
- [ ] Run Linux and portable Unix reader regressions plus the AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris cross-build matrix under Go 1.26.5. The Windows toolchain check does not validate those Unix targets.
- [x] Source-check `golang.org/x/sys/unix` API availability before using descriptor-relative publication: `Linkat` exists for Darwin, DragonFly, FreeBSD, NetBSD, and OpenBSD in v0.28.0, but not AIX or Solaris; implementation build tags and fallbacks now reflect that distinction.
- [x] User-reported Go 1.26.5 Windows combined stale-owner regression passed: `go test . -run '^(TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary|TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover)
- [x] User-reported Go 1.26.5 Windows result: `go test . -run '^TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root
- [x] Harden the Windows Recovery Epoch reader's close-error handling: both child-file and parent-directory `Close()` failures are now joined into the returned error, matching adjacent pinned-root readers; close order remains child before parent.
- [x] Harden the Unix Recovery Epoch reader and portable Unix Receipt Journal reader to join child-file close failures into their returned errors; the Unix Epoch reader also reports pinned-root directory close failures. Child-before-parent close ordering and bounded reads are preserved.
- [x] Extend close-error propagation to the Unix transaction-store reader (child file and pinned directory), Recovery Lease Marker root reader (pinned directory), and descriptor-relative marker publisher (pinned directory).

## Active task ledger

| ID | Priority | Module | Status | Progress |
|---|---|---|---|---:|
| P001 | P1 | Local toolchain / Git validation | 部分解除阻塞 | 40% |
| P002 | P1 | Receipt Journal readers | 进行中 | 80% |
| P003 | P1 | Recovery Epoch reader | 进行中 | 80% |
| P004 | P1 | Recovery Lease Marker publish/read/removal | 进行中 | 91% |

- **P001 — Restore a verifiable local Go 1.26 Bash environment.** Goal: inspect the post-timeout local branch/worktree without overwriting user changes and execute project validation. Acceptance: local branch is confirmed as `main`; worktree ownership is understood; Go 1.26.5 is available; relevant tests and builds report real Bash exit codes. Go 1.26.5 is confirmed on the user's Windows host, but the local branch/worktree and full-suite result remain unreported. The assistant execution container is not a repository checkout and has Go 1.23.2 only.
- **P002 — Harden Receipt Journal reads on Unix.** Goal: reject symlink/special-file substitution without blocking while retaining bounded frame validation. Acceptance: Linux and portable Unix regular-file, symlink, FIFO, frame-boundary and corruption tests pass; Unix cross-builds pass. Implementation and regression tests are present; runtime validation remains outstanding.
- **P003 — Harden Recovery Epoch reads on Unix.** Goal: open the epoch entry relative to a verified directory descriptor, reject final-component symlinks and special files without blocking, and retain the nine-byte corruption-detection bound. Acceptance: regular-file, symlink, FIFO, nine-byte-bound and epoch high-water tests pass on supported Unix targets; cross-builds pass. Implementation and targeted regression tests are present; runtime validation remains outstanding.
- **P004 — Harden Recovery Lease Marker publication, reads, and removal on Unix.** Audit JSON is now decoded fail-closed: duplicate keys (including case-folded aliases), unknown fields, and trailing JSON are rejected; dedicated parser regressions added. Runtime acceptance remains outstanding. Goal: reject symlink and special-file substitution without blocking, retain the 64 KiB size cap, use pinned-root operations where the target API supports them, and preserve no-replace publication semantics. Acceptance: direct/root-relative publish, read, and removal tests cover regular files, symlinks, FIFOs, size bounds, same-content entry replacement, root replacement, and existing-final-name collisions; full Windows suite and Unix cross-builds pass. Darwin, DragonFly, FreeBSD, NetBSD, and OpenBSD use descriptor-relative `Linkat` publication. AIX and Solaris do not expose `Linkat` in `x/sys/unix v0.28.0`, so their publication remains on the existing path-based no-replace fallback; this is an explicit platform security limitation, not equivalent root-replacement protection. Unix removal still has a final same-name race between identity recheck and `unlinkat`; runtime validation remains outstanding.

Progress snapshot: 4 active tasks; 0 completed, 4 in progress; mean task progress 72.5%; most recent implementation iteration 2026-12-28. Progress is implementation-stage only; no task is marked complete until runtime acceptance tests pass.

## 2026-12-28 — Reconcile stale lease Release assertion with fencing contract

- [x] Record user-reported `go test ./... -json -timeout=300s` result: exit 1 after the 5-minute package timeout. `TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary` expected `owner1.Release()` to succeed after epoch 2 had superseded epoch 1, but production correctly returned `ErrHostArgumentTransactionMutationReceiptStaleEpoch`.
- [x] Cross-check `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover`, which already requires the predecessor's `Release()` to return the same stale-epoch error while preserving the successor marker. Updated the earlier atomic-host-boundary test to assert the same contract; no production fencing behavior was weakened.
- [x] User-reported Windows Go 1.26.5 Bash result: `go test . -run '^TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary$' -count=1 -v -timeout=60s` passed (exit 0).
- [ ] Re-run the full package suite with a test timeout comfortably above 5 minutes and an outer command timeout that also exceeds it. The user's command wrapper previously reported its own timeout at 5m15s, so a longer Go `-timeout` alone will not help unless the outer execution limit is raised too.
- [x] Review the Windows recovery-gate open path and the existing cancellation regressions. The production opener performs synchronous `NtCreateFile` before the caller's post-open context check; the cancellation-during-open test exercises a deliberately blocked injected opener, not a blocked native filesystem syscall. The reported stack identifies the syscall active at the package alarm, but because the test had just started (`0s`) it does not prove the native open itself hung. Do not alter gate semantics until the second test is run alone with a dedicated timeout and its own elapsed-time/stack evidence.
- Validation: test assertion change committed as `6670fe9`; no test execution occurred in the assistant environment.

## 2026-12-28 — Make Recovery Lease Marker publication platform-API aware

- [x] Audit the complete marker lifecycle after the read/remove hardening. Publication still used `publishRecoveryLeaseMarkerAtRootWithOps` with joined pathnames on every non-Linux/non-Windows Unix target, so the root could be replaced between validation and link creation.
- [x] Add a descriptor-relative Unix publisher for Darwin, DragonFly, FreeBSD, NetBSD, and OpenBSD. It opens and verifies the root directory, creates the private temp entry with `openat(O_CREAT|O_EXCL|O_NOFOLLOW)`, writes and syncs the inode, publishes with no-replace `Linkat`, unlinks the private name relative to the same directory descriptor, and syncs the directory when the platform reports support.
- [x] Narrow the `Linkat` implementation build constraint to the five targets that actually expose `unix.Linkat` in `golang.org/x/sys v0.28.0`.
- [x] Add an AIX/Solaris-specific publisher that retains the existing no-replace path-based fallback. Source inspection found `Openat` and `Unlinkat` declarations but no `Linkat` wrapper for AIX or Solaris in this dependency version; do not make unsupported API calls or claim equivalent root-path race protection on these two targets.
- [x] Add regression tests for successful publication, temp-name cleanup, existing final-name no-replace behavior, and rejection of a replaced root identity.
- [ ] Execute the marker publish/read/remove regressions, full Windows suite, and the seven-target Unix cross-build matrix under Go 1.26.5. The user's last reported command only confirmed `go version`; no project test result has been supplied for these commits.
- Security boundary: descriptor-relative publication is implemented only where `Linkat` is available. AIX/Solaris retain a documented pathname fallback. Descriptor-relative removal still has a final same-name replacement window before `unlinkat`. CI/Actions were not inspected.

## 2026-12-28 — Pin the Unix Recovery Lease Marker root during removals

- [x] Audit the removal path separately from the root-relative reader. The existing `removeRecoveryEntryAtRoot` lived in the generic `!linux && !windows` fallback and used joined pathnames plus `os.Remove`, so Unix root-path replacement could redirect the final unlink despite the newly pinned read path.
- [x] Narrow `host_argument_transaction_recovery_lease_marker_root_fallback.go` to non-Linux/non-Windows/non-listed-Unix targets.
- [x] Add `host_argument_transaction_recovery_lease_marker_remove_unix.go`. It opens and identity-checks the root directory, uses `openat` with `O_NOFOLLOW|O_NONBLOCK` to inspect the entry, verifies inode identity and exact bounded contents, revalidates the root pathname, reopens the entry relative to the pinned directory, and unlinks through `unlinkat`.
- [x] Add deterministic tests for a root replacement after the initial metadata check and a same-content entry replacement. The root replacement must not redirect deletion into the replacement directory; the same-content replacement must not be mistaken for the originally inspected inode.
- [x] Inspect `golang.org/x/sys v0.28.0` Unix syscall declarations: `Openat` and `Unlinkat` are declared for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris. This is source/API inspection only, not cross-compilation.
- [ ] Run the new removal regressions and the complete Unix reader/epoch/receipt test matrix with Go 1.26.5; run the full Windows suite and Unix cross-builds. No tests were executed by the assistant in this iteration.
- Security boundary: descriptor-relative `unlinkat` prevents root pathname replacement from redirecting the operation. A final same-name replacement can still race between the last identity check and `unlinkat`; this fallback therefore retains the trusted, owner-controlled recovery-directory assumption and does not claim an atomic inode-bound unlink. CI/Actions were not inspected.

## 2026-12-28 — Pin the Unix Recovery Lease Marker root during reads

- [x] Inspect the portable `readRecoveryLeaseMarkerAtRoot` path: it validated the root pathname and then reopened the marker by a joined pathname, leaving a root-directory replacement window between validation and entry open.
- [x] Remove the generic pathname-based root-read implementation from `host_argument_transaction_recovery_lease_marker_root_fallback.go` while retaining its portable removal fallback.
- [x] Add `host_argument_transaction_recovery_lease_marker_root_unix.go`: open the store directory, compare the opened directory identity to the expected root, then use `unix.Openat(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; reject non-regular files and retain the 64 KiB bound.
- [x] Preserve the pathname-based root-reader fallback for JS/WASI and other non-Linux/non-Windows/non-Unix targets in `host_argument_transaction_recovery_lease_marker_root_other.go`; the Unix split must not leave those build targets without an implementation.
- [x] Extend the existing Unix marker reader test file with root-relative regular-file, symlink, and FIFO cases; keep tests consolidated within the same module test file.
- [ ] Validate direct and root-relative marker tests on Go 1.26.5 for supported Unix targets and run the full Windows suite. No tests were executed by the assistant in this iteration.
- Verification boundary: implementation and regression tests are committed; compile/runtime success remains unverified. CI/Actions were not inspected.

## 2026-12-28 — Harden portable Unix Recovery Lease Marker reads

- [x] Record the user-reported toolchain: `go1.26.5 windows/amd64`. This confirms Go 1.26 is available on the user's Windows host; it does not establish that the full suite passed or that Unix cross-builds ran.
- [x] Inspect `host_argument_transaction_recovery_lease_marker_read_other.go`: its `Lstat` then `OpenFile` sequence lacked `O_NOFOLLOW` on Unix. A raced symlink could be followed; a raced FIFO was not covered by a portable Unix-specific regression.
- [x] Narrow the generic marker-reader build constraint so AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris select a dedicated Unix implementation while Windows retains the generic implementation.
- [x] Add `host_argument_transaction_recovery_lease_marker_read_unix.go`: preserve the invocation-scoped post-Lstat test hook and identity/size checks, but open with `unix.Open(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; inspect the opened descriptor and reject non-regular files before accepting up to 64 KiB.
- [x] Add `host_argument_transaction_recovery_lease_marker_read_unix_test.go` for exact/over-limit reads, symlink rejection, and FIFO nonblocking behavior.
- [ ] Run the Windows full suite under the user's Go 1.26.5 environment, then run Unix tests and the seven-target Unix cross-build matrix. No test command has been executed by the assistant in this iteration.
- Verification boundary: implementation and tests are committed; source inspection does not establish compilation or runtime success. CI/Actions were not inspected.

## 2026-12-28 — Fix duplicate portable receipt symlink test declaration

- [x] Record the user-reported `go test ./... -json -timeout=300s` compile failure: `TestPortableReceiptJournalReaderRejectsSymlink` was declared both in `host_argument_test.go` and `host_argument_transaction_mutation_receipt_read_other_test.go`; package compilation stopped before running tests (zero failing test cases).
- [x] Keep the existing cross-platform symlink regression in `host_argument_test.go` (it skips Linux, where the portable pathname reader is not used).
- [x] Remove only the duplicate declaration from `host_argument_transaction_mutation_receipt_read_other_test.go`; retain its regular-file and directory rejection coverage.
- [ ] Re-run `go test ./... -json -timeout=300s` under the project's Go 1.26 toolchain and inspect the full JSON output for subsequent compile/runtime failures. The fix is committed remotely, but no local Bash execution is available in this assistant container.
- Verification boundary: this resolves the specific duplicate symbol visible in the supplied compiler diagnostic by source inspection; it is not a test pass. CI/Actions were not inspected.

## 2026-12-28 — Harden portable Unix Recovery Epoch reads

- [x] Re-read the current portable epoch fallback and confirm it still performs pathname-based checks before a potentially blocking open; the fallback read cap is applied only after open succeeds.
- [x] Add `host_argument_transaction_mutation_batch_recovery_epoch_read_unix.go`: open the verified store directory, compare its descriptor identity with the expected root, then use `unix.Openat(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; reject non-regular descriptors before reading at most nine bytes.
- [x] Narrow `host_argument_transaction_mutation_batch_recovery_epoch_read_fallback.go` so the Unix implementation owns AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris targets while Linux and Windows keep their existing specialized implementations.
- [x] Add `host_argument_transaction_mutation_batch_recovery_epoch_read_unix_test.go` covering regular-file reads and the nine-byte bound, symlink rejection, and nonblocking FIFO rejection. The test uses the existing x/sys Unix dependency; no unrelated production abstraction was introduced.
- [ ] Run the new Unix epoch tests, receipt reader tests, epoch high-water/corruption tests, and Go 1.26 cross-builds on all affected targets. No Bash test command ran because this execution container has no checkout and only Go 1.23.2.
- Verification boundary: source edits were committed to `main`; implementation and tests have not been compiled or executed here. Do not report tests as passing. CI/Actions were not inspected.


## 2026-12-28 — Implement nonblocking Unix receipt journal open

- [x] Reconfirm `main` as the only branch used for this iteration. Existing non-main branches were left untouched.
- [x] Replace the Unix receipt-reader path's `Lstat` + blocking `os.Open` sequence with `unix.Open(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; inspect the opened descriptor and reject non-regular files before reading the bounded journal frame.
- [x] Scope the generic pathname reader to targets outside the Unix build-tag set, so Unix targets select the nonblocking implementation while Linux retains its existing specialized implementation.
- [x] Reuse the existing `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking` in `host_argument_transaction_mutation_receipt_read_other_unix_test.go`; no new test file was created.
- [ ] Run the FIFO regression, receipt frame/corruption tests, and cross-builds for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris using Go 1.26. The existing regression is present but has not been executed in this environment.
- [ ] Review whether the same portable fallback risk in Recovery Epoch warrants a corresponding capability split after receipt-reader validation.
- Verification boundary: source changes are committed; no Bash test, vet, or cross-build ran. Do not report the regression as passing. CI/Actions were not inspected.


## 2026-12-28 — Recheck remote main and strengthen stale-lease handoff evidence

- [x] Reconfirm the remote default branch is `main`; branch listing also shows an existing `test/gosub-three-level-loop-boundaries` branch. Leave it untouched; all ongoing work remains restricted to `main`. Latest reviewed code/test change remains `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`.
- [x] Inspect commit `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`: it strengthens `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` to require the precise `ErrHostArgumentTransactionMutationReceiptStaleEpoch` from the predecessor's `Release()`, and compares successor marker bytes before/after the stale release before validating the successor lease. This is test-only; no production behavior changed in that commit.
- [x] Re-read the updated integration test in `host_argument_test.go` and confirm its assertions cover durable receipt state/epoch, stale predecessor Save rejection, exact stale Release classification, byte-for-byte successor marker preservation, and successor lease validity.
- [ ] Execute `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` and adjacent lease lifecycle tests on Go 1.26 in the supported Bash environment. Source inspection is not a test pass.
- [ ] Keep the Go 1.26 environment gate open: this execution environment has Go 1.23.2, no repository checkout, and DNS resolution for `github.com` fails. A direct Bash `git ls-remote` attempt exited 128 with `Could not resolve host: github.com`; do not claim local Git status, tests, or commits.
- [ ] Resume with the active validation sequence above once a Go 1.26 checkout is available. Do not make production changes without a reproducible defect and runtime evidence.
- Verification boundary: no project test or vet command ran in this iteration. CI/Actions were not inspected.

---

## 2026-12-28 — Audit file-backed recovery lease release fencing

- [x] Recheck repository metadata: default branch is `main`; the remote branch listing contains `main` and an existing `test/gosub-three-level-loop-boundaries`. Do not create, switch to, modify, or delete the latter; this workflow remains on `main`.
- [x] Review `host_argument_transaction_mutation_batch_recovery_lease.go` acquisition and release paths. Acquisition checks for an existing marker before allocating a fencing epoch, allocates the epoch before marker publication, publishes with no-replace semantics, and syncs the directory before returning the lease.
- [x] Review `fileHostArgumentTransactionMutationBatchRecoveryLease.Release`: it serializes through the operation gate; distinguishes an unexpected missing marker from a same-call unlink awaiting directory-sync retry; validates a changed marker as a newer owner only when identity fields match and the successor epoch is greater; refuses to remove a changed marker; and marks the lease released only after directory sync succeeds.
- [x] Cross-check the existing takeover regression in `host_argument_test.go`: stale predecessor Release must return the stale-epoch sentinel, leave successor marker bytes unchanged, and leave the successor lease valid.
- [ ] Execute the takeover regression plus missing-marker, directory-sync retry, stale-cleanup audit, and concurrent Release lifecycle tests with Go 1.26. Static source review is not runtime verification.
- [ ] Environment gate remains open: this Bash environment has Go 1.23.2, no local checkout, and failed GitHub DNS resolution. No project test, vet, or build ran in this iteration.
- Review outcome: no reproducible production defect established; do not change lease implementation without runtime evidence. CI/Actions remain excluded.

---

## 2026-12-28 — Review fencing-epoch readers and platform implementations

- [x] Inspect the Linux epoch reader and writer in `host_argument_transaction_mutation_batch_recovery_epoch_read_linux.go` and `host_argument_transaction_mutation_batch_recovery_epoch_write_linux.go`. Directory-relative `openat` uses `O_NOFOLLOW|O_NONBLOCK`, verifies regular-file type before reading, and caps the counter read at nine bytes; publication stages and syncs the eight-byte counter before rename and directory sync.
- [x] Inspect Windows epoch reader: it opens relative to the verified store directory, rejects directory/reparse attributes and non-regular handles, and limits reads to nine bytes.
- [x] Identify an additional portable-fallback hardening target in `host_argument_transaction_mutation_batch_recovery_epoch_read_fallback.go` / `host_argument_transaction_mutation_batch_recovery_epoch_write_fallback.go`: the reader performs `Lstat` followed by blocking pathname `Open`, then `SameFile`; a hostile replacement with a FIFO between those calls can block before descriptor validation. The fallback does cap bytes after opening, but that does not prevent the open-time race.
- [ ] Add a deterministic, bounded regression for epoch-reader path replacement where supported, and evaluate a platform-safe nonblocking/no-follow fallback or explicitly document the residual race on platforms without such primitives. Do not claim the Lstat/Open check removes the race.
- [ ] Run epoch corruption, symlink, FIFO, and high-water persistence tests on native Go 1.26 targets, including the portable fallback target.
- Review outcome: Linux and Windows reader paths appear bounded and reject special files based on source inspection; portable fallback retains a check-to-open race. No production edit made because target-platform reproduction and validation are unavailable in this environment. CI/Actions remain excluded.

---

## 2026-12-28 — Tighten portable epoch-reader regression scope

- [x] Inspect the existing `TestRecoveryEpochReadUsesOpenedRootAndRejectsSymlink` and `TestRecoveryEpochReadRejectsReplacementRootIdentity` coverage in `host_argument_test.go`: they verify regular-file reads, symlink rejection, and replacement-root identity, but do not exercise FIFO/special-file substitution or the Lstat-to-open race.
- [x] Confirm the generic `readRecoveryEpochFile` implementation uses `os.Lstat`, then blocking `os.Open`, then descriptor `Stat`/`SameFile`, and only afterward performs a 9-byte bounded read. Therefore the size bound does not mitigate a FIFO blocking during `Open`.
- [x] Distinguish the platform paths: Linux and Windows route through their own descriptor-relative implementations; the `!linux && !windows` path delegates to the generic pathname reader. The concern is specifically the portable fallback and any other caller of the generic helper, not the Linux/Windows specialized reader.
- [ ] Add a fallback-target FIFO test that runs the reader in a subprocess with a hard timeout (avoid leaking a permanently blocked goroutine); include replacement-race coverage if a deterministic injection seam can be introduced without weakening production behavior.
- [ ] Decide per supported fallback OS whether a native nonblocking/no-follow implementation can be provided; otherwise document the residual race as a platform limitation rather than asserting that `Lstat`/`SameFile` closes it.
- Validation status: source inspection only; no Go 1.26 runtime tests or cross-builds executed in this environment. CI/Actions remain excluded.

---

## 2026-12-28 — Review portable WAL snapshot-open race coverage

- [x] Inspect the portable WAL fallback in `host_argument_transaction_registry_wal_fs_other.go`: `openHostArgumentTransactionWALSnapshotWithHook` performs `Lstat`, then blocking `os.Open`, then descriptor/path identity checks. As with the epoch fallback, the later `SameFile` checks cannot prevent a FIFO substituted between the first two operations from blocking in `Open`.
- [x] Inspect `host_argument_transaction_registry_wal_other_test.go`: deterministic regular-file replacement tests exist for WAL and snapshot opens, but no FIFO replacement test currently exercises the snapshot-open boundary.
- [x] Inspect `host_argument_transaction_registry_wal_unix_fallback_test.go`: it already covers FIFO replacement during snapshot-temp cleanup using `O_NONBLOCK`; that is a separate path and does not cover portable snapshot opening.
- [ ] Add a subprocess-bounded FIFO replacement regression for `openHostArgumentTransactionWALSnapshotWithHook` on a target using `host_argument_transaction_registry_wal_fs_other.go`; preserve the existing deterministic regular-file replacement test.
- [ ] Evaluate whether each remaining fallback target can use a platform-specific nonblocking/no-follow open primitive. Do not change the shared fallback to a platform-specific syscall without build-tag isolation and native target validation.
- Validation status: source/test inspection only; no Go 1.26 test or cross-build executed. CI/Actions remain excluded.

---

## 2026-12-28 — Refine fallback FIFO scope and existing test patterns

- [x] Recheck build constraints before generalizing the WAL snapshot finding: `host_argument_transaction_registry_wal_fs_other.go` is selected only when the target is not Linux, Windows, Darwin, FreeBSD, OpenBSD, NetBSD, DragonFly, AIX, or Solaris. Darwin/BSD/AIX/Solaris have dedicated descriptor-relative snapshot readers; the pathname fallback finding must not be attributed to those targets.
- [x] Confirm the recovery epoch reader fallback is broader (`!linux && !windows`) and therefore remains a separate, wider portability concern than the WAL snapshot fallback.
- [x] Inspect the existing Unix receipt-journal FIFO regression in `host_argument_transaction_mutation_receipt_read_other_unix_test.go`: it uses a bounded wait and opens a FIFO writer after timeout to release a potentially blocked reader before failing. This is a useful cleanup pattern, but it is not a subprocess hard-timeout test and does not exercise WAL/epoch snapshot paths.
- [x] Resolve the WAL `fs_other` target set using `go tool dist list` plus Go build-tag aliases: after Android→Linux, iOS→Darwin, and illumos→Solaris matching, the remaining targets are `js`, `plan9`, and `wasip1`. These do not provide a POSIX named-pipe test target; do not add an inapplicable FIFO regression to this fallback. Preserve deterministic regular-file replacement coverage instead.
- [ ] For the broader epoch fallback, split Unix-like targets from non-Unix targets if introducing `O_NONBLOCK|O_NOFOLLOW` via `x/sys/unix`; preserve a portable implementation for targets without those flags and state its limits.
- Validation status: build-tag and source inspection only; no Go 1.26 native test or cross-build executed. CI/Actions remain excluded.

---

## 2026-12-28 — Correct WAL fallback FIFO target assumptions

- [x] Use Bash `go tool dist list` and `go help buildconstraint` to resolve implicit GOOS aliases: Android also matches Linux, iOS also matches Darwin, and illumos also matches Solaris.
- [x] Derive the actual `host_argument_transaction_registry_wal_fs_other.go` target set from its build constraint: among the listed GOOS values, only `js`, `plan9`, and `wasip1` remain. The earlier suggestion to target illumos for this fallback was incorrect because illumos selects the Solaris implementation.
- [x] Correct the active queue: do not add a POSIX FIFO regression to the WAL `fs_other` target set. Keep its deterministic regular-file replacement coverage; prioritize FIFO tests for the broader epoch fallback only on Unix-like targets that can create named pipes.
- [ ] Split the epoch fallback by supported OS capability and add a FIFO-safe reader implementation for applicable Unix targets; retain an explicit conservative fallback for targets without the required open flags/APIs.
- Validation boundary: only Go toolchain metadata/build-tag resolution was run under local Go 1.23.2. No repository checkout, project test, cross-build, or production edit. Go 1.26 environment gate remains open; CI/Actions excluded.

---

## 2026-12-28 — Identify an existing Unix FIFO regression failure in receipt reading

- [x] Re-read `host_argument_transaction_mutation_receipt_read_other.go`: its `!linux` implementation performs `Lstat` followed by blocking `os.Open`, then validates descriptor identity. A FIFO substituted before/during the open can block before the later checks.
- [x] Re-read `host_argument_transaction_mutation_receipt_read_other_unix_test.go`: `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking` runs that reader against a FIFO and waits two seconds. On timeout it opens a writer to release the blocked reader, then calls `t.Fatal`. Thus the test is a failure detector, not evidence that the current reader passes; source inspection predicts a failure on FIFO-capable targets selecting the `!linux` reader.
- [x] Confirm the existing Unix test's target set (`aix || darwin || dragonfly || freebsd || netbsd || openbsd || solaris`) and that the repository already depends on `golang.org/x/sys/unix`. Existing Darwin/BSD/AIX/Solaris WAL implementations demonstrate descriptor-relative `openat` and nonblocking/no-follow flags on several of those targets, but do not by themselves prove every Unix target's exact API availability.
- [x] Reconfirm the Recovery Epoch fallback has the same Lstat-to-blocking-Open weakness, with broader `!linux && !windows` selection; its generic helper additionally caps the read at nine bytes only after open succeeds.
- [ ] Fix the Unix receipt reader with a platform-scoped nonblocking/no-follow open, validate regular-file type before reading, and retain the existing frame-size validation. Keep a separate conservative reader for targets without those primitives.
- [ ] Apply the same capability split to Recovery Epoch reader; use directory-relative open where supported and preserve the nine-byte bound.
- [ ] Run `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking`, receipt corruption/frame-boundary tests, and epoch symlink/FIFO/high-water tests natively on Go 1.26 for each affected target. Do not mark these tests passing from static inspection.
- Finding classification: deterministic source-level defect in the current Unix receipt reader/test contract; runtime test has not been executed in this environment. No production code changed in this review because no Go 1.26 checkout/native Unix runner is available. CI/Actions excluded.

---

## Latest source-review notes (2026-12-28)


### 2026-12-28 — Recheck Windows root-relative recovery-gate open and timeout coverage

- [x] Re-read `openWindowsRecoveryGateAtRoot`: it pins the verified root directory handle, uses relative `NtCreateFile` with `FILE_OPEN_REPARSE_POINT` and no delete sharing, then verifies the returned handle is a regular non-reparse disk file. Existing-entry handling is an exclusive `FILE_CREATE` followed by `FILE_OPEN` on the name-collision path; it does not block on the package-local semaphore while the OS lock is held.
- [x] Re-read `acquireHostArgumentTransactionMutationBatchRecoveryGateWithOpener`: local semaphore wait is context-selectable; the native open itself is synchronous and has no cancellation primitive in this wrapper; after open, cancellation is checked before attempting the nonblocking OS lock and again after lock/identity validation.
- [x] Confirm existing coverage includes root replacement rejection, regular gate creation, root-relative competing-process serialization, and injected opener/validation cancellation cleanup. The injected opener test does not establish cancellation of a blocked native `NtCreateFile` call.
- [x] Review conclusion: no deterministic source-level deadlock was established. The reported stack's `0s` elapsed time remains consistent with the suite-wide timeout firing as this test began. Do not add an async goroutine wrapper around the native open: without a cancellable kernel operation that could leak a blocked goroutine and file/root handles.
- [ ] Obtain isolated Go 1.26.5 Windows results for `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` and `TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary`; if the former still hangs, capture its own timeout stack and elapsed time before changing native gate behavior.
- Validation: GitHub source review only. No local checkout, Windows runtime, Go 1.26.5 execution, or cross-build was available in this session. CI/Actions remain excluded.


### 2026-12-28 — Verify ambiguous recovery-lease publication failure contract

- [x] Re-read `TestRecoveryLeaseAcquireUsesInjectedDirectorySyncBoundary` and the `Acquire` publication sequence. The existing contract intentionally returns no lease when the post-publication directory sync fails, while retaining the visible marker: the sync result is ambiguous, so the store must fail closed rather than silently roll back ownership state.
- [x] Confirm the regression test requires explicit, externally verified stale-owner cleanup before that marker can be reclaimed. This is deliberate crash-safety behavior, not an orphan that may be automatically deleted or a safe case for Acquire to return a lease alongside an error.
- [x] Confirm the epoch sync-failure regression separately consumes the uncertain epoch and ensures the next acquisition advances to the next value instead of reusing it.
- [ ] Keep native Go 1.26.5 execution of the lease publication, epoch high-water, and Windows takeover regressions as an open validation gate; source inspection does not establish runtime success.
- Validation: existing test and production source reviewed on GitHub; no code changed and no test executed in this session. CI/Actions remain excluded.


### 2026-12-28 — Bind lease release authorization to an intact stale-cleanup audit

- [x] Re-read the release path: when the active marker is absent, a lease object may complete release only after finding a verified stale-cleanup audit bound to the exact original marker digest and operation identity.
- [x] Add `TestRecoveryLeaseReleaseRejectsTamperedStaleCleanupAudit`: acquire a lease, perform explicitly verified stale cleanup, alter the persisted audit's marker digest, and assert that the old lease's `Release` fails with the stale-epoch error instead of accepting the altered evidence.
- [ ] Run this regression together with `TestVerifiedStaleLeaseCleanupWaitsForInFlightReceiptPublication`, `TestMutationBatchRecoveryLeaseReleaseRejectsUnexpectedMissingMarker`, and the two Windows takeover/fencing regressions on Go 1.26.5.
- Validation: test added by source update only; it has not been executed in this environment. No claim of test success. CI/Actions remain excluded.


### 2026-12-28 — Reject ambiguous stale-cleanup audit JSON

- [x] Re-read the cleanup-audit reader and compare its decoder with the lease-marker decoder. The marker decoder rejects duplicate keys, unknown fields, and trailing JSON, but cleanup audits used permissive `json.Unmarshal`, which silently accepts duplicate keys and unknown fields.
- [x] Add a dedicated strict cleanup-audit decoder. It rejects duplicate keys (including case-insensitive aliases accepted by encoding/json), non-object roots, trailing JSON, and unknown fields before returning audit evidence.
- [x] Route stale-cleanup audit verification through the strict decoder; malformed evidence now fails closed rather than being interpreted using encoding/json's last-key-wins behavior.
- [x] Add focused regressions for valid audit JSON, duplicate keys, case-insensitive duplicate aliases, unknown fields, and trailing JSON in the existing consolidated `host_argument_test.go`.
- [ ] Execute the focused decoder and stale-cleanup release regressions under Go 1.26.5, followed by the relevant lease tests and full package suite. This environment has no repository checkout and cannot run the required native Windows validation.
- Validation: source and test changes committed directly to `main`; no local Bash test was run. CI/Actions remain excluded.


### 2026-12-28 — Record Windows Recovery Lease Release timeout after publisher-error regression

- [x] Record the user-reported `go test ./... -json -timeout=300s` result: exit 1 after the five-minute package timeout, with `TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError` as the only reported active test.
- [x] Trace the supplied stack to `lease.Release()` -> `removeRecoveryEntryAtRoot` -> deferred `dir.Close()` -> Windows `CloseHandle` at `host_argument_transaction_recovery_lease_marker_root_windows.go:77`. The publisher callback and its injected error assertions occur before the deferred Release, so the evidence localizes the stall to cleanup after publication-error propagation, not to the publisher callback.
- [x] Inspect the Windows removal implementation: it opens a read-only child handle, verifies exact bytes and identity, reopens the same entry with DELETE access, marks that handle for deletion, closes the child handle, then returns through the directory-handle close defer. The stack alone does not establish whether the kernel close is blocked by pending deletion, a filesystem/filter driver, or another Windows handle interaction.
- [ ] Re-run `go test . -run '^TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError$' -count=1 -v -timeout=45s` on Go 1.26.5 Windows with an outer command timeout above 60 seconds, preserving the complete stack if it reproduces.
- [ ] Run the successful Windows root-relative marker removal regression `TestRecoveryLeaseMarkerRootReadAndRemove` independently. Do not use `TestRecoveryLeaseMarkerRootRemovalRejectsReplacedContents` as the unlink-path probe: it rejects changed bytes before reaching the delete operation and therefore cannot exercise the hanging successful-removal path. Then run the Release regression independently to distinguish low-level removal from lease lifecycle.
- [ ] Add narrowly scoped phase diagnostics or an injectable close boundary only after the isolated run confirms the exact blocking phase; do not weaken pinned-root deletion, skip closing handles, or change publisher error propagation as a speculative workaround.
- Validation: user-reported full-suite run failed by timeout; no local checkout or Windows runtime is available in the assistant execution container. No test pass is inferred. CI/Actions remain excluded.


### 2026-12-28 — Correct the Windows marker-removal isolation probe

- [x] Inspect the existing positive-path regression `TestRecoveryLeaseMarkerRootReadAndRemove`: it writes a marker, reads it, calls `removeRecoveryEntryAtRoot` with matching bytes, and verifies the entry is absent. This is the correct isolated probe for the successful unlink path.
- [x] Correct the prior diagnostic recommendation: `TestRecoveryLeaseMarkerRootRemovalRejectsReplacedContents` intentionally supplies mismatching expected bytes and returns before opening the DELETE handle or calling `NtSetInformationFile`; it cannot reproduce a hang at the directory-handle close after successful deletion.
- [ ] Run `go test . -run '^TestRecoveryLeaseMarkerRootReadAndRemove$' -count=1 -v -timeout=45s` on Go 1.26.5 Windows. If it times out at the same directory CloseHandle, the problem is in the low-level successful removal path and not specific to Lease.Release.
- [ ] If the positive low-level removal test passes, run `go test . -run '^TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError$' -count=1 -v -timeout=45s` and compare the Release path. Keep the outer shell/reply timeout above 60 seconds so the Go timeout stack is preserved.
- Validation: source/test inspection only; no local checkout or Windows runtime is available here. No tests executed. CI/Actions remain excluded.


### 2026-12-28 — Confirm the Go 1.26.5 Windows close boundary

- [x] Inspect the Go 1.26.5 Windows runtime source used by the reported toolchain. `internal/poll.(*FD).Close` decrements the descriptor reference and waits for destruction; `FD.destroy` unregisters the poller and calls `syscall.CloseHandle` for ordinary file handles. This is consistent with the supplied stack and confirms the observed block is inside the native handle-close call, not in the lease mutex, marker read, or Go file I/O path.
- [x] Re-check `removeRecoveryEntryAtRoot`: the read handle is explicitly closed before the delete-capable handle is opened; the delete-capable child handle is explicitly closed after the synchronous `NtSetInformationFile(FileDispositionInformation)` call; only then does the deferred parent directory handle close run. The source uses a synchronous child handle and validates the NTSTATUS/IO_STATUS_BLOCK, but source inspection cannot establish why the filesystem blocks while closing the parent handle.
- [ ] Use the positive-path test `TestRecoveryLeaseMarkerRootReadAndRemove` as the first Windows isolation run, then compare with `TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError`. If the positive-path test reproduces, add phase-level test instrumentation around directory open, child open/read/close, disposition call, delete-handle close, and parent close before changing production behavior.
- Validation: Go 1.26.5 runtime source and repository source inspected remotely; no project tests executed because this environment has no checkout or Windows runtime. No production change is justified yet. CI/Actions remain excluded.


### 2026-12-28 — Review Go os.File wrapping of native Windows directory handles

- [x] Trace the directory-handle construction in `openHostArgumentTransactionStoreDirectoryPlatform`: `CreateFile` returns a synchronous directory handle, `os.NewFile` wraps it, metadata and reparse-point checks run, and callers later pass `dir.Fd()` as `OBJECT_ATTRIBUTES.RootDirectory` to synchronous `NtCreateFile` calls.
- [x] Compare with Go 1.26.5 Windows `os.File.Fd` and `internal/poll.FD.Close/destroy`: `Fd` disassociates the handle from IOCP before exposing it; Close waits for FD destruction, which ultimately invokes `CloseHandle`. No project-owned asynchronous operation or outstanding read on the parent directory handle is apparent in the inspected removal path.
- [x] This reduces (but does not eliminate) the likelihood that an outstanding Go file-I/O operation is keeping the parent directory descriptor alive. It does not explain a native `CloseHandle` stall, and it is not sufficient evidence to change the handle wrapper or bypass `os.File.Close`.
- [ ] On the affected Windows host, run `TestRecoveryLeaseMarkerRootReadAndRemove` first. If it reproduces, instrument only the test path with phase logs immediately before/after directory open, child read close, DELETE-handle open, `NtSetInformationFile`, DELETE-handle close, and parent close. Capture whether the native call returns and whether the child entry is absent before the parent close.
- Validation: remote source review only; no Go tests executed. No production changes. CI/Actions excluded.


### 2026-12-28 — Corrected Windows os.File runtime interpretation

- [x] Inspect Go 1.26.5 `internal/syscall/windows.IsNonblock`: it queries `FileModeInformation` with `NtQueryInformationFile` and classifies handles carrying synchronous-I/O mode bits as blocking.
- [x] The project's directory `CreateFile` flags do not include `FILE_FLAG_OVERLAPPED`, and the native child opens explicitly request `FILE_SYNCHRONOUS_IO_NONALERT`. Therefore `os.NewFile` wraps these as blocking handles; subsequent `dir.Fd()` does not disassociate an IOCP association because the descriptor is not pollable/overlapped. Correct the earlier shorthand that implied this path necessarily disassociates IOCP.
- [x] Go's `os.NewFile` does perform the `IsNonblock` query during wrapping, but that occurs immediately after handle creation, before this path issues child operations. The supplied hang stack is later in `CloseHandle`; there is no evidence that the initial mode query is the reported blocking point.
- [ ] Keep the next experiment unchanged: run the positive-path `TestRecoveryLeaseMarkerRootReadAndRemove` on the affected Windows host; if it reproduces, collect phase logs around the native operations before making a production change.
- Validation: Go 1.26.5 source inspection and repository source inspection only; no project tests executed. No production changes. CI/Actions excluded.


### 2026-12-28 — Cross-path check of Windows pinned-directory close

- [x] Confirm the pinned root is opened by `CreateFile` with read-attributes, synchronize, list-directory, and add-file access, shared read/write/delete, and backup-semantics plus open-reparse-point flags. It is then checked for directory type, captured identity, and non-reparse status.
- [x] Compare the marker removal path with independent Windows code paths: `cleanupRecoveryTempsAtRootWithEnumerationHook`, `cleanupHostArgumentTransactionStoreOrphanTemps`, marker reads, marker publication, and directory sync all open the same pinned-root abstraction and close the resulting `os.File` handle. The temp cleanup and staging cleanup paths also perform child unlink operations before closing the root handle.
- [x] This indicates the observed parent-directory `CloseHandle` stall may be a shared pinned-directory-handle lifecycle issue rather than unique to marker removal. It is not proof: these paths may differ in filesystem state, access pattern, or whether the directory contains pending-delete entries.
- [x] The shared close path means a useful discriminating experiment should compare: (1) open/validate/close an otherwise idle pinned directory; (2) open/read/close a child then close the directory; (3) open DELETE child, mark delete, close child, then close directory. Keep each case in an isolated temporary directory and log before/after each close. This can be implemented as Windows-only tests using the existing helpers, without weakening production behavior.
- [ ] Do not change production handle flags or replace `os.File.Close` until the above cases run on the affected Windows filesystem. In particular, do not remove the parent close or ignore close errors.
- Validation: source inspection only; no Go tests executed. CI/Actions excluded.


### 2026-12-28 — Add isolated Windows pinned-directory close probes

- [x] Added Windows-only `TestWindowsPinnedDirectoryCloseStages` in the existing Windows platform test file, with three independent subtests: idle directory open/close; child open/read/close followed by parent close; and DELETE child open/disposition/close followed by parent close.
- [x] Each operation emits a `t.Log` stage marker. Run with `-v` and a bounded Go timeout to identify the last completed native-handle boundary if the affected host stalls.
- [x] The delete case verifies the child pathname is absent after the DELETE handle closes and before the parent directory close, separating namespace completion from the final parent-handle close.
- [ ] Execute on the affected Windows host before changing production handle behavior. Suggested command: `go test . -run '^TestWindowsPinnedDirectoryCloseStages$' -count=1 -v -timeout=60s`; keep the outer command timeout above 75 seconds so the Go timeout stack is retained.
- Validation: source edit only; no Windows runtime available in this environment. No Go tests claimed. CI/Actions excluded.


### 2026-12-28 — Avoid redundant Windows receipt-directory handle close after no-op sync

- [x] Triage the new Windows timeout in `TestMutationBatchReconcilesInOrderAndPersistsEachReceipt`: the stack reaches `FileHostArgumentTransactionMutationReceiptStore.Save -> syncRoot -> syncHostArgumentTransactionStoreDirectory -> dir.Close -> CloseHandle`.
- [x] Confirm Windows reports receipt directory-entry sync as unsupported and `syncWALSnapshotDirectory` is a no-op on `!unix`. The previous receipt `syncRoot` path nevertheless opened a verified directory handle solely to run that no-op and immediately close the handle.
- [x] Change the default receipt `syncRoot` path to skip this redundant open/close when `DirectorySyncSupported()` is false. The Save call sites reach this boundary only after journal reading/validation or publication through the verified pinned-directory path. Explicit injected `syncDirectory` callbacks retain their existing root-validation and error-propagation behavior; platforms with real directory sync retain the platform implementation.
- [x] Existing tests already cover observable injected sync failures, retry after ambiguous publication, directory-sync capability reporting, removed roots, and replacement directories. These paths were reviewed as regression coverage; they were not executed in this environment.
- [ ] Run the focused Windows regression first: `go test . -run '^(TestMutationBatchReconcilesInOrderAndPersistsEachReceipt|TestFileMutationReceiptStoreDirectorySyncCapabilityMatchesPlatformImplementation|TestFileMutationReceiptStoreReportsRemovedDirectory|TestFileMutationReceiptStoreRejectsBackingPathReplacedByFile|TestFileMutationReceiptStoreRejectsBackingDirectoryReplacedByDirectory)$' -count=1 -v -timeout=90s`. Then run the previously added `TestWindowsPinnedDirectoryCloseStages` separately to continue diagnosing the broader CloseHandle issue.
- Validation: remote source change and test-coverage review only. No Go tests executed; Windows runtime is unavailable in this environment. CI/Actions excluded.


### 2026-12-28 — Isolate Windows recovery-epoch child-handle close

- [x] Triage `TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion`: the new stack no longer points at receipt-directory sync. It stops in `readRecoveryEpochFileAtRecoveryRoot` at the deferred `file.Close()`, after the epoch file has been opened relative to the pinned recovery root, metadata-validated, and read.
- [x] Confirm the Windows epoch reader closes the child epoch file before the deferred parent directory handle. The reported stack identifies the child file's `CloseHandle`, not the receipt store's directory-sync path. The earlier receipt sync optimization therefore does not address this independent close boundary.
- [x] Extend `TestWindowsPinnedDirectoryCloseStages` with `read-recovery-epoch-through-pinned-root`, which writes a valid eight-byte epoch counter and invokes the exact production Windows reader. This complements the generic child-read/parent-close probe and isolates the epoch reader's complete open/validate/read/child-close/parent-close sequence.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root$' -count=1 -v -timeout=60s` on the affected Windows host. Compare with the existing `read-child-then-close-directory` subtest and capture the final stage.
- [ ] If the epoch-reader probe hangs, collect a second stack and filesystem/antivirus context before changing handle access flags or replacing `os.File.Close`. Do not skip closing the epoch handle: that would leak handles and weaken lifecycle guarantees.
- Validation: remote source inspection and Windows-only test addition; no Go tests executed here. CI/Actions excluded.
 -count=1 -v -timeout=60s` passed (exit 0). This confirms the corrected stale-owner atomic-host-boundary regression passes independently; it does not validate the full package or the other test that appeared in the earlier timeout stack.
- [ ] Run `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` independently under Go 1.26.5 Windows, then run it together with `TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary`. The second reported test previously appeared in the timeout stack with `(0s)` elapsed and was inside the Windows gate-open syscall when the package-wide 5-minute alarm fired. The report does not establish an isolated hang; use a dedicated timeout before diagnosing a gate deadlock.
- [ ] Re-run the full package suite with a test timeout comfortably above 5 minutes and an outer command timeout that also exceeds it. The user's command wrapper currently reports its own timeout at 5m15s, so a longer Go `-timeout` alone will not help unless the outer execution limit is raised too.
- [x] Review the Windows recovery-gate open path and the existing cancellation regressions. The production opener performs synchronous `NtCreateFile` before the caller's post-open context check; the cancellation-during-open test exercises a deliberately blocked injected opener, not a blocked native filesystem syscall. The reported stack identifies the syscall active at the package alarm, but because the test had just started (`0s`) it does not prove the native open itself hung. Do not alter gate semantics until the second test is run alone with a dedicated timeout and its own elapsed-time/stack evidence.
- Validation: test assertion change committed as `6670fe9`; no test execution occurred in the assistant environment.

## 2026-12-28 — Make Recovery Lease Marker publication platform-API aware

- [x] Audit the complete marker lifecycle after the read/remove hardening. Publication still used `publishRecoveryLeaseMarkerAtRootWithOps` with joined pathnames on every non-Linux/non-Windows Unix target, so the root could be replaced between validation and link creation.
- [x] Add a descriptor-relative Unix publisher for Darwin, DragonFly, FreeBSD, NetBSD, and OpenBSD. It opens and verifies the root directory, creates the private temp entry with `openat(O_CREAT|O_EXCL|O_NOFOLLOW)`, writes and syncs the inode, publishes with no-replace `Linkat`, unlinks the private name relative to the same directory descriptor, and syncs the directory when the platform reports support.
- [x] Narrow the `Linkat` implementation build constraint to the five targets that actually expose `unix.Linkat` in `golang.org/x/sys v0.28.0`.
- [x] Add an AIX/Solaris-specific publisher that retains the existing no-replace path-based fallback. Source inspection found `Openat` and `Unlinkat` declarations but no `Linkat` wrapper for AIX or Solaris in this dependency version; do not make unsupported API calls or claim equivalent root-path race protection on these two targets.
- [x] Add regression tests for successful publication, temp-name cleanup, existing final-name no-replace behavior, and rejection of a replaced root identity.
- [ ] Execute the marker publish/read/remove regressions, full Windows suite, and the seven-target Unix cross-build matrix under Go 1.26.5. The user's last reported command only confirmed `go version`; no project test result has been supplied for these commits.
- Security boundary: descriptor-relative publication is implemented only where `Linkat` is available. AIX/Solaris retain a documented pathname fallback. Descriptor-relative removal still has a final same-name replacement window before `unlinkat`. CI/Actions were not inspected.

## 2026-12-28 — Pin the Unix Recovery Lease Marker root during removals

- [x] Audit the removal path separately from the root-relative reader. The existing `removeRecoveryEntryAtRoot` lived in the generic `!linux && !windows` fallback and used joined pathnames plus `os.Remove`, so Unix root-path replacement could redirect the final unlink despite the newly pinned read path.
- [x] Narrow `host_argument_transaction_recovery_lease_marker_root_fallback.go` to non-Linux/non-Windows/non-listed-Unix targets.
- [x] Add `host_argument_transaction_recovery_lease_marker_remove_unix.go`. It opens and identity-checks the root directory, uses `openat` with `O_NOFOLLOW|O_NONBLOCK` to inspect the entry, verifies inode identity and exact bounded contents, revalidates the root pathname, reopens the entry relative to the pinned directory, and unlinks through `unlinkat`.
- [x] Add deterministic tests for a root replacement after the initial metadata check and a same-content entry replacement. The root replacement must not redirect deletion into the replacement directory; the same-content replacement must not be mistaken for the originally inspected inode.
- [x] Inspect `golang.org/x/sys v0.28.0` Unix syscall declarations: `Openat` and `Unlinkat` are declared for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris. This is source/API inspection only, not cross-compilation.
- [ ] Run the new removal regressions and the complete Unix reader/epoch/receipt test matrix with Go 1.26.5; run the full Windows suite and Unix cross-builds. No tests were executed by the assistant in this iteration.
- Security boundary: descriptor-relative `unlinkat` prevents root pathname replacement from redirecting the operation. A final same-name replacement can still race between the last identity check and `unlinkat`; this fallback therefore retains the trusted, owner-controlled recovery-directory assumption and does not claim an atomic inode-bound unlink. CI/Actions were not inspected.

## 2026-12-28 — Pin the Unix Recovery Lease Marker root during reads

- [x] Inspect the portable `readRecoveryLeaseMarkerAtRoot` path: it validated the root pathname and then reopened the marker by a joined pathname, leaving a root-directory replacement window between validation and entry open.
- [x] Remove the generic pathname-based root-read implementation from `host_argument_transaction_recovery_lease_marker_root_fallback.go` while retaining its portable removal fallback.
- [x] Add `host_argument_transaction_recovery_lease_marker_root_unix.go`: open the store directory, compare the opened directory identity to the expected root, then use `unix.Openat(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; reject non-regular files and retain the 64 KiB bound.
- [x] Preserve the pathname-based root-reader fallback for JS/WASI and other non-Linux/non-Windows/non-Unix targets in `host_argument_transaction_recovery_lease_marker_root_other.go`; the Unix split must not leave those build targets without an implementation.
- [x] Extend the existing Unix marker reader test file with root-relative regular-file, symlink, and FIFO cases; keep tests consolidated within the same module test file.
- [ ] Validate direct and root-relative marker tests on Go 1.26.5 for supported Unix targets and run the full Windows suite. No tests were executed by the assistant in this iteration.
- Verification boundary: implementation and regression tests are committed; compile/runtime success remains unverified. CI/Actions were not inspected.

## 2026-12-28 — Harden portable Unix Recovery Lease Marker reads

- [x] Record the user-reported toolchain: `go1.26.5 windows/amd64`. This confirms Go 1.26 is available on the user's Windows host; it does not establish that the full suite passed or that Unix cross-builds ran.
- [x] Inspect `host_argument_transaction_recovery_lease_marker_read_other.go`: its `Lstat` then `OpenFile` sequence lacked `O_NOFOLLOW` on Unix. A raced symlink could be followed; a raced FIFO was not covered by a portable Unix-specific regression.
- [x] Narrow the generic marker-reader build constraint so AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris select a dedicated Unix implementation while Windows retains the generic implementation.
- [x] Add `host_argument_transaction_recovery_lease_marker_read_unix.go`: preserve the invocation-scoped post-Lstat test hook and identity/size checks, but open with `unix.Open(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; inspect the opened descriptor and reject non-regular files before accepting up to 64 KiB.
- [x] Add `host_argument_transaction_recovery_lease_marker_read_unix_test.go` for exact/over-limit reads, symlink rejection, and FIFO nonblocking behavior.
- [ ] Run the Windows full suite under the user's Go 1.26.5 environment, then run Unix tests and the seven-target Unix cross-build matrix. No test command has been executed by the assistant in this iteration.
- Verification boundary: implementation and tests are committed; source inspection does not establish compilation or runtime success. CI/Actions were not inspected.

## 2026-12-28 — Fix duplicate portable receipt symlink test declaration

- [x] Record the user-reported `go test ./... -json -timeout=300s` compile failure: `TestPortableReceiptJournalReaderRejectsSymlink` was declared both in `host_argument_test.go` and `host_argument_transaction_mutation_receipt_read_other_test.go`; package compilation stopped before running tests (zero failing test cases).
- [x] Keep the existing cross-platform symlink regression in `host_argument_test.go` (it skips Linux, where the portable pathname reader is not used).
- [x] Remove only the duplicate declaration from `host_argument_transaction_mutation_receipt_read_other_test.go`; retain its regular-file and directory rejection coverage.
- [ ] Re-run `go test ./... -json -timeout=300s` under the project's Go 1.26 toolchain and inspect the full JSON output for subsequent compile/runtime failures. The fix is committed remotely, but no local Bash execution is available in this assistant container.
- Verification boundary: this resolves the specific duplicate symbol visible in the supplied compiler diagnostic by source inspection; it is not a test pass. CI/Actions were not inspected.

## 2026-12-28 — Harden portable Unix Recovery Epoch reads

- [x] Re-read the current portable epoch fallback and confirm it still performs pathname-based checks before a potentially blocking open; the fallback read cap is applied only after open succeeds.
- [x] Add `host_argument_transaction_mutation_batch_recovery_epoch_read_unix.go`: open the verified store directory, compare its descriptor identity with the expected root, then use `unix.Openat(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; reject non-regular descriptors before reading at most nine bytes.
- [x] Narrow `host_argument_transaction_mutation_batch_recovery_epoch_read_fallback.go` so the Unix implementation owns AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris targets while Linux and Windows keep their existing specialized implementations.
- [x] Add `host_argument_transaction_mutation_batch_recovery_epoch_read_unix_test.go` covering regular-file reads and the nine-byte bound, symlink rejection, and nonblocking FIFO rejection. The test uses the existing x/sys Unix dependency; no unrelated production abstraction was introduced.
- [ ] Run the new Unix epoch tests, receipt reader tests, epoch high-water/corruption tests, and Go 1.26 cross-builds on all affected targets. No Bash test command ran because this execution container has no checkout and only Go 1.23.2.
- Verification boundary: source edits were committed to `main`; implementation and tests have not been compiled or executed here. Do not report tests as passing. CI/Actions were not inspected.


## 2026-12-28 — Implement nonblocking Unix receipt journal open

- [x] Reconfirm `main` as the only branch used for this iteration. Existing non-main branches were left untouched.
- [x] Replace the Unix receipt-reader path's `Lstat` + blocking `os.Open` sequence with `unix.Open(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; inspect the opened descriptor and reject non-regular files before reading the bounded journal frame.
- [x] Scope the generic pathname reader to targets outside the Unix build-tag set, so Unix targets select the nonblocking implementation while Linux retains its existing specialized implementation.
- [x] Reuse the existing `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking` in `host_argument_transaction_mutation_receipt_read_other_unix_test.go`; no new test file was created.
- [ ] Run the FIFO regression, receipt frame/corruption tests, and cross-builds for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris using Go 1.26. The existing regression is present but has not been executed in this environment.
- [ ] Review whether the same portable fallback risk in Recovery Epoch warrants a corresponding capability split after receipt-reader validation.
- Verification boundary: source changes are committed; no Bash test, vet, or cross-build ran. Do not report the regression as passing. CI/Actions were not inspected.


## 2026-12-28 — Recheck remote main and strengthen stale-lease handoff evidence

- [x] Reconfirm the remote default branch is `main`; branch listing also shows an existing `test/gosub-three-level-loop-boundaries` branch. Leave it untouched; all ongoing work remains restricted to `main`. Latest reviewed code/test change remains `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`.
- [x] Inspect commit `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`: it strengthens `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` to require the precise `ErrHostArgumentTransactionMutationReceiptStaleEpoch` from the predecessor's `Release()`, and compares successor marker bytes before/after the stale release before validating the successor lease. This is test-only; no production behavior changed in that commit.
- [x] Re-read the updated integration test in `host_argument_test.go` and confirm its assertions cover durable receipt state/epoch, stale predecessor Save rejection, exact stale Release classification, byte-for-byte successor marker preservation, and successor lease validity.
- [ ] Execute `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` and adjacent lease lifecycle tests on Go 1.26 in the supported Bash environment. Source inspection is not a test pass.
- [ ] Keep the Go 1.26 environment gate open: this execution environment has Go 1.23.2, no repository checkout, and DNS resolution for `github.com` fails. A direct Bash `git ls-remote` attempt exited 128 with `Could not resolve host: github.com`; do not claim local Git status, tests, or commits.
- [ ] Resume with the active validation sequence above once a Go 1.26 checkout is available. Do not make production changes without a reproducible defect and runtime evidence.
- Verification boundary: no project test or vet command ran in this iteration. CI/Actions were not inspected.

---

## 2026-12-28 — Audit file-backed recovery lease release fencing

- [x] Recheck repository metadata: default branch is `main`; the remote branch listing contains `main` and an existing `test/gosub-three-level-loop-boundaries`. Do not create, switch to, modify, or delete the latter; this workflow remains on `main`.
- [x] Review `host_argument_transaction_mutation_batch_recovery_lease.go` acquisition and release paths. Acquisition checks for an existing marker before allocating a fencing epoch, allocates the epoch before marker publication, publishes with no-replace semantics, and syncs the directory before returning the lease.
- [x] Review `fileHostArgumentTransactionMutationBatchRecoveryLease.Release`: it serializes through the operation gate; distinguishes an unexpected missing marker from a same-call unlink awaiting directory-sync retry; validates a changed marker as a newer owner only when identity fields match and the successor epoch is greater; refuses to remove a changed marker; and marks the lease released only after directory sync succeeds.
- [x] Cross-check the existing takeover regression in `host_argument_test.go`: stale predecessor Release must return the stale-epoch sentinel, leave successor marker bytes unchanged, and leave the successor lease valid.
- [ ] Execute the takeover regression plus missing-marker, directory-sync retry, stale-cleanup audit, and concurrent Release lifecycle tests with Go 1.26. Static source review is not runtime verification.
- [ ] Environment gate remains open: this Bash environment has Go 1.23.2, no local checkout, and failed GitHub DNS resolution. No project test, vet, or build ran in this iteration.
- Review outcome: no reproducible production defect established; do not change lease implementation without runtime evidence. CI/Actions remain excluded.

---

## 2026-12-28 — Review fencing-epoch readers and platform implementations

- [x] Inspect the Linux epoch reader and writer in `host_argument_transaction_mutation_batch_recovery_epoch_read_linux.go` and `host_argument_transaction_mutation_batch_recovery_epoch_write_linux.go`. Directory-relative `openat` uses `O_NOFOLLOW|O_NONBLOCK`, verifies regular-file type before reading, and caps the counter read at nine bytes; publication stages and syncs the eight-byte counter before rename and directory sync.
- [x] Inspect Windows epoch reader: it opens relative to the verified store directory, rejects directory/reparse attributes and non-regular handles, and limits reads to nine bytes.
- [x] Identify an additional portable-fallback hardening target in `host_argument_transaction_mutation_batch_recovery_epoch_read_fallback.go` / `host_argument_transaction_mutation_batch_recovery_epoch_write_fallback.go`: the reader performs `Lstat` followed by blocking pathname `Open`, then `SameFile`; a hostile replacement with a FIFO between those calls can block before descriptor validation. The fallback does cap bytes after opening, but that does not prevent the open-time race.
- [ ] Add a deterministic, bounded regression for epoch-reader path replacement where supported, and evaluate a platform-safe nonblocking/no-follow fallback or explicitly document the residual race on platforms without such primitives. Do not claim the Lstat/Open check removes the race.
- [ ] Run epoch corruption, symlink, FIFO, and high-water persistence tests on native Go 1.26 targets, including the portable fallback target.
- Review outcome: Linux and Windows reader paths appear bounded and reject special files based on source inspection; portable fallback retains a check-to-open race. No production edit made because target-platform reproduction and validation are unavailable in this environment. CI/Actions remain excluded.

---

## 2026-12-28 — Tighten portable epoch-reader regression scope

- [x] Inspect the existing `TestRecoveryEpochReadUsesOpenedRootAndRejectsSymlink` and `TestRecoveryEpochReadRejectsReplacementRootIdentity` coverage in `host_argument_test.go`: they verify regular-file reads, symlink rejection, and replacement-root identity, but do not exercise FIFO/special-file substitution or the Lstat-to-open race.
- [x] Confirm the generic `readRecoveryEpochFile` implementation uses `os.Lstat`, then blocking `os.Open`, then descriptor `Stat`/`SameFile`, and only afterward performs a 9-byte bounded read. Therefore the size bound does not mitigate a FIFO blocking during `Open`.
- [x] Distinguish the platform paths: Linux and Windows route through their own descriptor-relative implementations; the `!linux && !windows` path delegates to the generic pathname reader. The concern is specifically the portable fallback and any other caller of the generic helper, not the Linux/Windows specialized reader.
- [ ] Add a fallback-target FIFO test that runs the reader in a subprocess with a hard timeout (avoid leaking a permanently blocked goroutine); include replacement-race coverage if a deterministic injection seam can be introduced without weakening production behavior.
- [ ] Decide per supported fallback OS whether a native nonblocking/no-follow implementation can be provided; otherwise document the residual race as a platform limitation rather than asserting that `Lstat`/`SameFile` closes it.
- Validation status: source inspection only; no Go 1.26 runtime tests or cross-builds executed in this environment. CI/Actions remain excluded.

---

## 2026-12-28 — Review portable WAL snapshot-open race coverage

- [x] Inspect the portable WAL fallback in `host_argument_transaction_registry_wal_fs_other.go`: `openHostArgumentTransactionWALSnapshotWithHook` performs `Lstat`, then blocking `os.Open`, then descriptor/path identity checks. As with the epoch fallback, the later `SameFile` checks cannot prevent a FIFO substituted between the first two operations from blocking in `Open`.
- [x] Inspect `host_argument_transaction_registry_wal_other_test.go`: deterministic regular-file replacement tests exist for WAL and snapshot opens, but no FIFO replacement test currently exercises the snapshot-open boundary.
- [x] Inspect `host_argument_transaction_registry_wal_unix_fallback_test.go`: it already covers FIFO replacement during snapshot-temp cleanup using `O_NONBLOCK`; that is a separate path and does not cover portable snapshot opening.
- [ ] Add a subprocess-bounded FIFO replacement regression for `openHostArgumentTransactionWALSnapshotWithHook` on a target using `host_argument_transaction_registry_wal_fs_other.go`; preserve the existing deterministic regular-file replacement test.
- [ ] Evaluate whether each remaining fallback target can use a platform-specific nonblocking/no-follow open primitive. Do not change the shared fallback to a platform-specific syscall without build-tag isolation and native target validation.
- Validation status: source/test inspection only; no Go 1.26 test or cross-build executed. CI/Actions remain excluded.

---

## 2026-12-28 — Refine fallback FIFO scope and existing test patterns

- [x] Recheck build constraints before generalizing the WAL snapshot finding: `host_argument_transaction_registry_wal_fs_other.go` is selected only when the target is not Linux, Windows, Darwin, FreeBSD, OpenBSD, NetBSD, DragonFly, AIX, or Solaris. Darwin/BSD/AIX/Solaris have dedicated descriptor-relative snapshot readers; the pathname fallback finding must not be attributed to those targets.
- [x] Confirm the recovery epoch reader fallback is broader (`!linux && !windows`) and therefore remains a separate, wider portability concern than the WAL snapshot fallback.
- [x] Inspect the existing Unix receipt-journal FIFO regression in `host_argument_transaction_mutation_receipt_read_other_unix_test.go`: it uses a bounded wait and opens a FIFO writer after timeout to release a potentially blocked reader before failing. This is a useful cleanup pattern, but it is not a subprocess hard-timeout test and does not exercise WAL/epoch snapshot paths.
- [x] Resolve the WAL `fs_other` target set using `go tool dist list` plus Go build-tag aliases: after Android→Linux, iOS→Darwin, and illumos→Solaris matching, the remaining targets are `js`, `plan9`, and `wasip1`. These do not provide a POSIX named-pipe test target; do not add an inapplicable FIFO regression to this fallback. Preserve deterministic regular-file replacement coverage instead.
- [ ] For the broader epoch fallback, split Unix-like targets from non-Unix targets if introducing `O_NONBLOCK|O_NOFOLLOW` via `x/sys/unix`; preserve a portable implementation for targets without those flags and state its limits.
- Validation status: build-tag and source inspection only; no Go 1.26 native test or cross-build executed. CI/Actions remain excluded.

---

## 2026-12-28 — Correct WAL fallback FIFO target assumptions

- [x] Use Bash `go tool dist list` and `go help buildconstraint` to resolve implicit GOOS aliases: Android also matches Linux, iOS also matches Darwin, and illumos also matches Solaris.
- [x] Derive the actual `host_argument_transaction_registry_wal_fs_other.go` target set from its build constraint: among the listed GOOS values, only `js`, `plan9`, and `wasip1` remain. The earlier suggestion to target illumos for this fallback was incorrect because illumos selects the Solaris implementation.
- [x] Correct the active queue: do not add a POSIX FIFO regression to the WAL `fs_other` target set. Keep its deterministic regular-file replacement coverage; prioritize FIFO tests for the broader epoch fallback only on Unix-like targets that can create named pipes.
- [ ] Split the epoch fallback by supported OS capability and add a FIFO-safe reader implementation for applicable Unix targets; retain an explicit conservative fallback for targets without the required open flags/APIs.
- Validation boundary: only Go toolchain metadata/build-tag resolution was run under local Go 1.23.2. No repository checkout, project test, cross-build, or production edit. Go 1.26 environment gate remains open; CI/Actions excluded.

---

## 2026-12-28 — Identify an existing Unix FIFO regression failure in receipt reading

- [x] Re-read `host_argument_transaction_mutation_receipt_read_other.go`: its `!linux` implementation performs `Lstat` followed by blocking `os.Open`, then validates descriptor identity. A FIFO substituted before/during the open can block before the later checks.
- [x] Re-read `host_argument_transaction_mutation_receipt_read_other_unix_test.go`: `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking` runs that reader against a FIFO and waits two seconds. On timeout it opens a writer to release the blocked reader, then calls `t.Fatal`. Thus the test is a failure detector, not evidence that the current reader passes; source inspection predicts a failure on FIFO-capable targets selecting the `!linux` reader.
- [x] Confirm the existing Unix test's target set (`aix || darwin || dragonfly || freebsd || netbsd || openbsd || solaris`) and that the repository already depends on `golang.org/x/sys/unix`. Existing Darwin/BSD/AIX/Solaris WAL implementations demonstrate descriptor-relative `openat` and nonblocking/no-follow flags on several of those targets, but do not by themselves prove every Unix target's exact API availability.
- [x] Reconfirm the Recovery Epoch fallback has the same Lstat-to-blocking-Open weakness, with broader `!linux && !windows` selection; its generic helper additionally caps the read at nine bytes only after open succeeds.
- [ ] Fix the Unix receipt reader with a platform-scoped nonblocking/no-follow open, validate regular-file type before reading, and retain the existing frame-size validation. Keep a separate conservative reader for targets without those primitives.
- [ ] Apply the same capability split to Recovery Epoch reader; use directory-relative open where supported and preserve the nine-byte bound.
- [ ] Run `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking`, receipt corruption/frame-boundary tests, and epoch symlink/FIFO/high-water tests natively on Go 1.26 for each affected target. Do not mark these tests passing from static inspection.
- Finding classification: deterministic source-level defect in the current Unix receipt reader/test contract; runtime test has not been executed in this environment. No production code changed in this review because no Go 1.26 checkout/native Unix runner is available. CI/Actions excluded.

---

## Latest source-review notes (2026-12-28)


### 2026-12-28 — Recheck Windows root-relative recovery-gate open and timeout coverage

- [x] Re-read `openWindowsRecoveryGateAtRoot`: it pins the verified root directory handle, uses relative `NtCreateFile` with `FILE_OPEN_REPARSE_POINT` and no delete sharing, then verifies the returned handle is a regular non-reparse disk file. Existing-entry handling is an exclusive `FILE_CREATE` followed by `FILE_OPEN` on the name-collision path; it does not block on the package-local semaphore while the OS lock is held.
- [x] Re-read `acquireHostArgumentTransactionMutationBatchRecoveryGateWithOpener`: local semaphore wait is context-selectable; the native open itself is synchronous and has no cancellation primitive in this wrapper; after open, cancellation is checked before attempting the nonblocking OS lock and again after lock/identity validation.
- [x] Confirm existing coverage includes root replacement rejection, regular gate creation, root-relative competing-process serialization, and injected opener/validation cancellation cleanup. The injected opener test does not establish cancellation of a blocked native `NtCreateFile` call.
- [x] Review conclusion: no deterministic source-level deadlock was established. The reported stack's `0s` elapsed time remains consistent with the suite-wide timeout firing as this test began. Do not add an async goroutine wrapper around the native open: without a cancellable kernel operation that could leak a blocked goroutine and file/root handles.
- [ ] Obtain isolated Go 1.26.5 Windows results for `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` and `TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary`; if the former still hangs, capture its own timeout stack and elapsed time before changing native gate behavior.
- Validation: GitHub source review only. No local checkout, Windows runtime, Go 1.26.5 execution, or cross-build was available in this session. CI/Actions remain excluded.


### 2026-12-28 — Verify ambiguous recovery-lease publication failure contract

- [x] Re-read `TestRecoveryLeaseAcquireUsesInjectedDirectorySyncBoundary` and the `Acquire` publication sequence. The existing contract intentionally returns no lease when the post-publication directory sync fails, while retaining the visible marker: the sync result is ambiguous, so the store must fail closed rather than silently roll back ownership state.
- [x] Confirm the regression test requires explicit, externally verified stale-owner cleanup before that marker can be reclaimed. This is deliberate crash-safety behavior, not an orphan that may be automatically deleted or a safe case for Acquire to return a lease alongside an error.
- [x] Confirm the epoch sync-failure regression separately consumes the uncertain epoch and ensures the next acquisition advances to the next value instead of reusing it.
- [ ] Keep native Go 1.26.5 execution of the lease publication, epoch high-water, and Windows takeover regressions as an open validation gate; source inspection does not establish runtime success.
- Validation: existing test and production source reviewed on GitHub; no code changed and no test executed in this session. CI/Actions remain excluded.


### 2026-12-28 — Bind lease release authorization to an intact stale-cleanup audit

- [x] Re-read the release path: when the active marker is absent, a lease object may complete release only after finding a verified stale-cleanup audit bound to the exact original marker digest and operation identity.
- [x] Add `TestRecoveryLeaseReleaseRejectsTamperedStaleCleanupAudit`: acquire a lease, perform explicitly verified stale cleanup, alter the persisted audit's marker digest, and assert that the old lease's `Release` fails with the stale-epoch error instead of accepting the altered evidence.
- [ ] Run this regression together with `TestVerifiedStaleLeaseCleanupWaitsForInFlightReceiptPublication`, `TestMutationBatchRecoveryLeaseReleaseRejectsUnexpectedMissingMarker`, and the two Windows takeover/fencing regressions on Go 1.26.5.
- Validation: test added by source update only; it has not been executed in this environment. No claim of test success. CI/Actions remain excluded.


### 2026-12-28 — Reject ambiguous stale-cleanup audit JSON

- [x] Re-read the cleanup-audit reader and compare its decoder with the lease-marker decoder. The marker decoder rejects duplicate keys, unknown fields, and trailing JSON, but cleanup audits used permissive `json.Unmarshal`, which silently accepts duplicate keys and unknown fields.
- [x] Add a dedicated strict cleanup-audit decoder. It rejects duplicate keys (including case-insensitive aliases accepted by encoding/json), non-object roots, trailing JSON, and unknown fields before returning audit evidence.
- [x] Route stale-cleanup audit verification through the strict decoder; malformed evidence now fails closed rather than being interpreted using encoding/json's last-key-wins behavior.
- [x] Add focused regressions for valid audit JSON, duplicate keys, case-insensitive duplicate aliases, unknown fields, and trailing JSON in the existing consolidated `host_argument_test.go`.
- [ ] Execute the focused decoder and stale-cleanup release regressions under Go 1.26.5, followed by the relevant lease tests and full package suite. This environment has no repository checkout and cannot run the required native Windows validation.
- Validation: source and test changes committed directly to `main`; no local Bash test was run. CI/Actions remain excluded.


### 2026-12-28 — Record Windows Recovery Lease Release timeout after publisher-error regression

- [x] Record the user-reported `go test ./... -json -timeout=300s` result: exit 1 after the five-minute package timeout, with `TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError` as the only reported active test.
- [x] Trace the supplied stack to `lease.Release()` -> `removeRecoveryEntryAtRoot` -> deferred `dir.Close()` -> Windows `CloseHandle` at `host_argument_transaction_recovery_lease_marker_root_windows.go:77`. The publisher callback and its injected error assertions occur before the deferred Release, so the evidence localizes the stall to cleanup after publication-error propagation, not to the publisher callback.
- [x] Inspect the Windows removal implementation: it opens a read-only child handle, verifies exact bytes and identity, reopens the same entry with DELETE access, marks that handle for deletion, closes the child handle, then returns through the directory-handle close defer. The stack alone does not establish whether the kernel close is blocked by pending deletion, a filesystem/filter driver, or another Windows handle interaction.
- [ ] Re-run `go test . -run '^TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError$' -count=1 -v -timeout=45s` on Go 1.26.5 Windows with an outer command timeout above 60 seconds, preserving the complete stack if it reproduces.
- [ ] Run the successful Windows root-relative marker removal regression `TestRecoveryLeaseMarkerRootReadAndRemove` independently. Do not use `TestRecoveryLeaseMarkerRootRemovalRejectsReplacedContents` as the unlink-path probe: it rejects changed bytes before reaching the delete operation and therefore cannot exercise the hanging successful-removal path. Then run the Release regression independently to distinguish low-level removal from lease lifecycle.
- [ ] Add narrowly scoped phase diagnostics or an injectable close boundary only after the isolated run confirms the exact blocking phase; do not weaken pinned-root deletion, skip closing handles, or change publisher error propagation as a speculative workaround.
- Validation: user-reported full-suite run failed by timeout; no local checkout or Windows runtime is available in the assistant execution container. No test pass is inferred. CI/Actions remain excluded.


### 2026-12-28 — Correct the Windows marker-removal isolation probe

- [x] Inspect the existing positive-path regression `TestRecoveryLeaseMarkerRootReadAndRemove`: it writes a marker, reads it, calls `removeRecoveryEntryAtRoot` with matching bytes, and verifies the entry is absent. This is the correct isolated probe for the successful unlink path.
- [x] Correct the prior diagnostic recommendation: `TestRecoveryLeaseMarkerRootRemovalRejectsReplacedContents` intentionally supplies mismatching expected bytes and returns before opening the DELETE handle or calling `NtSetInformationFile`; it cannot reproduce a hang at the directory-handle close after successful deletion.
- [ ] Run `go test . -run '^TestRecoveryLeaseMarkerRootReadAndRemove$' -count=1 -v -timeout=45s` on Go 1.26.5 Windows. If it times out at the same directory CloseHandle, the problem is in the low-level successful removal path and not specific to Lease.Release.
- [ ] If the positive low-level removal test passes, run `go test . -run '^TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError$' -count=1 -v -timeout=45s` and compare the Release path. Keep the outer shell/reply timeout above 60 seconds so the Go timeout stack is preserved.
- Validation: source/test inspection only; no local checkout or Windows runtime is available here. No tests executed. CI/Actions remain excluded.


### 2026-12-28 — Confirm the Go 1.26.5 Windows close boundary

- [x] Inspect the Go 1.26.5 Windows runtime source used by the reported toolchain. `internal/poll.(*FD).Close` decrements the descriptor reference and waits for destruction; `FD.destroy` unregisters the poller and calls `syscall.CloseHandle` for ordinary file handles. This is consistent with the supplied stack and confirms the observed block is inside the native handle-close call, not in the lease mutex, marker read, or Go file I/O path.
- [x] Re-check `removeRecoveryEntryAtRoot`: the read handle is explicitly closed before the delete-capable handle is opened; the delete-capable child handle is explicitly closed after the synchronous `NtSetInformationFile(FileDispositionInformation)` call; only then does the deferred parent directory handle close run. The source uses a synchronous child handle and validates the NTSTATUS/IO_STATUS_BLOCK, but source inspection cannot establish why the filesystem blocks while closing the parent handle.
- [ ] Use the positive-path test `TestRecoveryLeaseMarkerRootReadAndRemove` as the first Windows isolation run, then compare with `TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError`. If the positive-path test reproduces, add phase-level test instrumentation around directory open, child open/read/close, disposition call, delete-handle close, and parent close before changing production behavior.
- Validation: Go 1.26.5 runtime source and repository source inspected remotely; no project tests executed because this environment has no checkout or Windows runtime. No production change is justified yet. CI/Actions remain excluded.


### 2026-12-28 — Review Go os.File wrapping of native Windows directory handles

- [x] Trace the directory-handle construction in `openHostArgumentTransactionStoreDirectoryPlatform`: `CreateFile` returns a synchronous directory handle, `os.NewFile` wraps it, metadata and reparse-point checks run, and callers later pass `dir.Fd()` as `OBJECT_ATTRIBUTES.RootDirectory` to synchronous `NtCreateFile` calls.
- [x] Compare with Go 1.26.5 Windows `os.File.Fd` and `internal/poll.FD.Close/destroy`: `Fd` disassociates the handle from IOCP before exposing it; Close waits for FD destruction, which ultimately invokes `CloseHandle`. No project-owned asynchronous operation or outstanding read on the parent directory handle is apparent in the inspected removal path.
- [x] This reduces (but does not eliminate) the likelihood that an outstanding Go file-I/O operation is keeping the parent directory descriptor alive. It does not explain a native `CloseHandle` stall, and it is not sufficient evidence to change the handle wrapper or bypass `os.File.Close`.
- [ ] On the affected Windows host, run `TestRecoveryLeaseMarkerRootReadAndRemove` first. If it reproduces, instrument only the test path with phase logs immediately before/after directory open, child read close, DELETE-handle open, `NtSetInformationFile`, DELETE-handle close, and parent close. Capture whether the native call returns and whether the child entry is absent before the parent close.
- Validation: remote source review only; no Go tests executed. No production changes. CI/Actions excluded.


### 2026-12-28 — Corrected Windows os.File runtime interpretation

- [x] Inspect Go 1.26.5 `internal/syscall/windows.IsNonblock`: it queries `FileModeInformation` with `NtQueryInformationFile` and classifies handles carrying synchronous-I/O mode bits as blocking.
- [x] The project's directory `CreateFile` flags do not include `FILE_FLAG_OVERLAPPED`, and the native child opens explicitly request `FILE_SYNCHRONOUS_IO_NONALERT`. Therefore `os.NewFile` wraps these as blocking handles; subsequent `dir.Fd()` does not disassociate an IOCP association because the descriptor is not pollable/overlapped. Correct the earlier shorthand that implied this path necessarily disassociates IOCP.
- [x] Go's `os.NewFile` does perform the `IsNonblock` query during wrapping, but that occurs immediately after handle creation, before this path issues child operations. The supplied hang stack is later in `CloseHandle`; there is no evidence that the initial mode query is the reported blocking point.
- [ ] Keep the next experiment unchanged: run the positive-path `TestRecoveryLeaseMarkerRootReadAndRemove` on the affected Windows host; if it reproduces, collect phase logs around the native operations before making a production change.
- Validation: Go 1.26.5 source inspection and repository source inspection only; no project tests executed. No production changes. CI/Actions excluded.


### 2026-12-28 — Cross-path check of Windows pinned-directory close

- [x] Confirm the pinned root is opened by `CreateFile` with read-attributes, synchronize, list-directory, and add-file access, shared read/write/delete, and backup-semantics plus open-reparse-point flags. It is then checked for directory type, captured identity, and non-reparse status.
- [x] Compare the marker removal path with independent Windows code paths: `cleanupRecoveryTempsAtRootWithEnumerationHook`, `cleanupHostArgumentTransactionStoreOrphanTemps`, marker reads, marker publication, and directory sync all open the same pinned-root abstraction and close the resulting `os.File` handle. The temp cleanup and staging cleanup paths also perform child unlink operations before closing the root handle.
- [x] This indicates the observed parent-directory `CloseHandle` stall may be a shared pinned-directory-handle lifecycle issue rather than unique to marker removal. It is not proof: these paths may differ in filesystem state, access pattern, or whether the directory contains pending-delete entries.
- [x] The shared close path means a useful discriminating experiment should compare: (1) open/validate/close an otherwise idle pinned directory; (2) open/read/close a child then close the directory; (3) open DELETE child, mark delete, close child, then close directory. Keep each case in an isolated temporary directory and log before/after each close. This can be implemented as Windows-only tests using the existing helpers, without weakening production behavior.
- [ ] Do not change production handle flags or replace `os.File.Close` until the above cases run on the affected Windows filesystem. In particular, do not remove the parent close or ignore close errors.
- Validation: source inspection only; no Go tests executed. CI/Actions excluded.


### 2026-12-28 — Add isolated Windows pinned-directory close probes

- [x] Added Windows-only `TestWindowsPinnedDirectoryCloseStages` in the existing Windows platform test file, with three independent subtests: idle directory open/close; child open/read/close followed by parent close; and DELETE child open/disposition/close followed by parent close.
- [x] Each operation emits a `t.Log` stage marker. Run with `-v` and a bounded Go timeout to identify the last completed native-handle boundary if the affected host stalls.
- [x] The delete case verifies the child pathname is absent after the DELETE handle closes and before the parent directory close, separating namespace completion from the final parent-handle close.
- [ ] Execute on the affected Windows host before changing production handle behavior. Suggested command: `go test . -run '^TestWindowsPinnedDirectoryCloseStages$' -count=1 -v -timeout=60s`; keep the outer command timeout above 75 seconds so the Go timeout stack is retained.
- Validation: source edit only; no Windows runtime available in this environment. No Go tests claimed. CI/Actions excluded.


### 2026-12-28 — Avoid redundant Windows receipt-directory handle close after no-op sync

- [x] Triage the new Windows timeout in `TestMutationBatchReconcilesInOrderAndPersistsEachReceipt`: the stack reaches `FileHostArgumentTransactionMutationReceiptStore.Save -> syncRoot -> syncHostArgumentTransactionStoreDirectory -> dir.Close -> CloseHandle`.
- [x] Confirm Windows reports receipt directory-entry sync as unsupported and `syncWALSnapshotDirectory` is a no-op on `!unix`. The previous receipt `syncRoot` path nevertheless opened a verified directory handle solely to run that no-op and immediately close the handle.
- [x] Change the default receipt `syncRoot` path to skip this redundant open/close when `DirectorySyncSupported()` is false. The Save call sites reach this boundary only after journal reading/validation or publication through the verified pinned-directory path. Explicit injected `syncDirectory` callbacks retain their existing root-validation and error-propagation behavior; platforms with real directory sync retain the platform implementation.
- [x] Existing tests already cover observable injected sync failures, retry after ambiguous publication, directory-sync capability reporting, removed roots, and replacement directories. These paths were reviewed as regression coverage; they were not executed in this environment.
- [ ] Run the focused Windows regression first: `go test . -run '^(TestMutationBatchReconcilesInOrderAndPersistsEachReceipt|TestFileMutationReceiptStoreDirectorySyncCapabilityMatchesPlatformImplementation|TestFileMutationReceiptStoreReportsRemovedDirectory|TestFileMutationReceiptStoreRejectsBackingPathReplacedByFile|TestFileMutationReceiptStoreRejectsBackingDirectoryReplacedByDirectory)$' -count=1 -v -timeout=90s`. Then run the previously added `TestWindowsPinnedDirectoryCloseStages` separately to continue diagnosing the broader CloseHandle issue.
- Validation: remote source change and test-coverage review only. No Go tests executed; Windows runtime is unavailable in this environment. CI/Actions excluded.


### 2026-12-28 — Isolate Windows recovery-epoch child-handle close

- [x] Triage `TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion`: the new stack no longer points at receipt-directory sync. It stops in `readRecoveryEpochFileAtRecoveryRoot` at the deferred `file.Close()`, after the epoch file has been opened relative to the pinned recovery root, metadata-validated, and read.
- [x] Confirm the Windows epoch reader closes the child epoch file before the deferred parent directory handle. The reported stack identifies the child file's `CloseHandle`, not the receipt store's directory-sync path. The earlier receipt sync optimization therefore does not address this independent close boundary.
- [x] Extend `TestWindowsPinnedDirectoryCloseStages` with `read-recovery-epoch-through-pinned-root`, which writes a valid eight-byte epoch counter and invokes the exact production Windows reader. This complements the generic child-read/parent-close probe and isolates the epoch reader's complete open/validate/read/child-close/parent-close sequence.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root$' -count=1 -v -timeout=60s` on the affected Windows host. Compare with the existing `read-child-then-close-directory` subtest and capture the final stage.
- [ ] If the epoch-reader probe hangs, collect a second stack and filesystem/antivirus context before changing handle access flags or replacing `os.File.Close`. Do not skip closing the epoch handle: that would leak handles and weaken lifecycle guarantees.
- Validation: remote source inspection and Windows-only test addition; no Go tests executed here. CI/Actions excluded.


## 2026-12-28 — Record atomic host-boundary fencing regression pass

- [x] Record the user-reported Bash result under Go 1.26.5 Windows: `go test . -run '^TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary$' -count=1 -v -timeout=60s` passed with exit 0.
- [x] User-reported independent predecessor-lease test passed (exit 0): `go test . -run '^TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover$' -count=1 -v -timeout=60s`.

## 2026-12-28 — Record combined stale-owner fencing regressions pass

- [x] User-reported Go 1.26.5 Windows Bash result: `go test . -run '^(TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary|TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover)$' -count=1 -v -timeout=120s` passed (exit 0).
- [x] Both stale-owner regressions pass together in one package process, covering atomic Host-boundary fencing and predecessor lease rejection after takeover.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root$' -count=1 -v -timeout=60s` on the affected Windows host; capture the final `stage:` log.
- [ ] Re-run the full suite only after confirming local branch/worktree state and arranging an outer Bash timeout longer than the Go test timeout.
- Validation: user-reported local Bash test passed (exit 0); no test was run in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Propagate Windows Recovery Epoch close errors

- [x] Review the Windows Recovery Epoch reader against adjacent pinned-root readers and find that its two deferred `Close()` calls silently discarded errors.
- [x] Change the reader to use named return values and join child-file and parent-directory close failures into the returned error, preserving the child-before-parent close order and existing bounded read/identity checks.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root$' -count=1 -v -timeout=60s` on Go 1.26.5 Windows. This diagnostic is still needed to determine whether native `CloseHandle` blocks; propagating returned close errors does not fix or explain a blocking close.
- [ ] Run the focused Recovery Epoch reader, recovery lease reopen/retry, and Windows package regressions after the close-stage probe.
- Validation: source change committed; no Bash tests executed in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Propagate Unix epoch and receipt journal close errors

- [x] Review portable Unix Recovery Epoch and Receipt Journal readers after the Windows close-error hardening; both silently discarded file close failures, and the epoch reader also discarded pinned-root directory close failures.
- [x] Update the Unix Recovery Epoch reader to join file and directory close failures into its named return error while preserving descriptor-relative `openat`, `O_NOFOLLOW`, `O_NONBLOCK`, regular-file validation, and the nine-byte read bound.
- [x] Update the portable Unix Receipt Journal reader to join file close failures into its named return error while preserving `O_NOFOLLOW`, `O_NONBLOCK`, regular-file validation, and frame validation.
- [ ] Run Unix reader tests and cross-builds for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris with Go 1.26.5; no runtime or cross-build validation was available in the assistant environment.
- [ ] Run the Windows pinned-root close probe to determine whether the reported native `CloseHandle` block reproduces after the close-error propagation change.
- Validation: source changes committed; no Bash tests executed in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Complete close-error propagation across pinned Unix readers

- [x] Continue the Unix descriptor-reader audit: the transaction-store reader silently discarded both child-file and pinned-directory close failures; the Recovery Lease Marker root reader discarded its pinned-directory close failure; the descriptor-relative marker publisher discarded its pinned-directory close failure.
- [x] Join those close failures into named return errors with `errors.Join`, preserving existing read, validation, publication, and sync errors. The transaction-store reader retains child-before-parent close order.
- [ ] Run the portable Unix reader and recovery-marker regression suites and the seven-target Go 1.26.5 cross-build matrix; execution remains pending in the user's environment.
- Validation: source changes committed directly to `main`; no Bash tests or cross-builds executed in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Extend close-error handling to Linux readers and Unix marker removal

- [x] Audit Linux-specific Receipt Journal and Recovery Epoch readers; both still discarded child-file close errors despite the portable Unix equivalents being hardened.
- [x] Join Linux child-file close failures into returned errors while preserving `O_NOFOLLOW`, `O_NONBLOCK`, regular-file checks, frame validation, and the nine-byte epoch read bound.
- [x] Audit descriptor-relative Unix Recovery Lease Marker removal; it reported child descriptor errors but discarded the pinned root directory close failure. Join that failure into the removal result without changing unlink ordering or identity checks.
- [ ] Run Linux and portable Unix reader/marker regression tests under Go 1.26.5, then execute the AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris cross-build matrix.
- [ ] Run the Windows pinned-root Recovery Epoch close probe; this remains independent and unverified.
- Validation: three source changes committed directly to `main`; no local Bash tests or cross-builds executed in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Finish Linux Recovery Lease Marker reader/publisher close handling

- [x] Audit Linux-specific marker operations after the cross-platform reader changes. The pathname marker reader discarded its file close error; the pinned-root marker reader discarded both child-file and directory close errors; the publisher discarded directory close errors and deferred temp-file close failures on early exits.
- [x] Join close failures into named return errors for both Linux marker readers and the publisher. Track whether the temp file has already been explicitly closed so the deferred cleanup does not treat a second `Close` as a new failure; preserve the original explicit close error when it occurs.
- [x] Also harden the standalone Linux recovery-epoch counter reader to propagate its file close error.
- [ ] Run Linux marker/epoch/receipt regression tests and the full package suite under Go 1.26.5; no test execution occurred in the assistant environment.
- [ ] Run the Windows pinned-root epoch close probe and the seven supported Unix cross-builds; both remain pending.
- Validation: four Linux production files updated and verified on remote `main`; CI/Actions excluded.


## 2026-12-28 — Reassess Recovery Epoch close stall and Linux marker publisher cleanup

- [x] Reconfirm the active remote development ref is `main` at `23ac86a93715a984e2c3c1d2a646a1e82bc727db`; no other branch was selected or modified.
- [x] Inspect the Windows pinned-root Recovery Epoch reader after the reported full-suite timeout. Its child-file and parent-directory `Close()` failures are now joined into the returned error, but the calls remain synchronous; error propagation cannot resolve a `CloseHandle` that itself blocks. Keep the isolated `TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root` probe as a required diagnostic, and do not claim the timeout is fixed without its Windows Bash result.
- [x] Reinspect the Linux root-relative Recovery Lease Marker publisher: the temp file is synced and explicitly closed before no-replace `linkat`; deferred cleanup closes the temp file on early exits and joins close errors, then closes the pinned directory. Existing publication ordering and owner-preservation behavior remain unchanged.
- [x] Confirm the marker publisher's existing regression coverage remains consolidated in `host_argument_test.go`; no per-case test file was added.
- [ ] Obtain the isolated Windows Recovery Epoch close-stage result, then rerun the named reopen/retry regression and full Go 1.26.5 suite with an outer Bash timeout longer than the Go test timeout. The stale-owner pair passing does not cover this close-stage failure.
- [ ] Run the Linux/portable Unix reader and marker regressions plus the seven-target Unix cross-build matrix; source inspection is not a substitute for execution.
- Validation: remote source review only. No Bash test, cross-build, or local worktree inspection was available in this assistant environment; no test is marked passed from this review. CI/Actions remain intentionally excluded.


## 2026-12-28 — Reconcile reported receipt retry test with remote main

- [x] Recheck the latest remote `main` ref (`3210aa32a09572e945b0ad39fdb40dc41e3f126c`) before further edits; repository default branch and active branch remain `main`.
- [x] Inspect the complete remote `host_argument_test.go` and receipt-store implementation around directory-sync retry. Remote main contains `TestFileMutationReceiptStoreReopenResyncsPublishedReceiptAfterDirectorySyncFailure` and the idempotent `Save` path calls `syncRoot()` when the already-published receipt exactly matches.
- [x] The user-reported test name `TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion` is not present in the current remote main test source. Do not infer that the local failure has been fixed or that the test is obsolete: the earlier timed-out pull left the user's actual local branch/worktree status unverified, and the reported test may exist in local-only changes or a different checkout state.
- [ ] Before changing the receipt retry implementation or synchronizing code, obtain the user's current Bash `git status --short --branch`, `git rev-parse HEAD`, and the exact test source/result. Preserve any local modifications; do not reset, clean, or overwrite them.
- [ ] Once local/remote provenance is reconciled, inspect whether the reported recovery-lease-fenced retry path uses the same receipt store instance, a reopened store, or a different wrapper; verify the journal remains contiguous and exactly one version is published after sync retry.
- Validation: remote source inspection only. No Bash test was executed and no runtime result is inferred. CI/Actions remain excluded.


## 2026-12-28 — Correct receipt retry test inventory and narrow Windows close diagnosis

- [x] Correct the previous iteration's test-inventory statement: the current remote `main` does contain `TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion` in `host_argument_test.go` (around line 17603). The earlier claim that this test was absent was an inspection error; do not use that claim to explain the user's timeout.
- [x] Re-read the complete regression. It publishes Applying, injects a post-publication directory-sync failure for Applied, verifies the frame through a newly opened store, retries through the reopened store under the same live lease, and asserts the journal versions are exactly `[1 2]` plus a final successful reopen/load.
- [x] Re-read the Windows epoch reader and the Windows pinned-directory stage probe. The reader opens the pinned root, opens the child relative to it, reads at most nine bytes, then closes the child and parent via deferred `os.File.Close`; close errors are joined, but a synchronous close that does not return remains outside error handling.
- [x] The existing Windows probe separates idle directory close, child-read then child/parent close, production epoch-reader close path, and child-delete then parent close. Its logs can identify the last completed stage when run with `-v`.
- [ ] Obtain the exact Windows Bash output for `go test . -run '^TestWindowsPinnedDirectoryCloseStages$' -count=1 -v -timeout=60s`. Do not alter handle flags, close order, or replace the pinned-root reader speculatively before this stage evidence is available.
- [ ] Then rerun `go test . -run '^TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion$' -count=1 -v -timeout=120s`, followed by the full package suite with an outer Bash timeout longer than the Go timeout.
- Validation: remote source inspection only; no Bash tests or cross-builds executed. CI/Actions remain excluded.


## 2026-12-28 — Add stage-level callbacks to the Windows Recovery Epoch close probe

- [x] Keep the public/internal production entry point `readRecoveryEpochFileAtRecoveryRoot` behavior unchanged: it delegates to a private helper with both close callbacks bound to `os.File.Close`.
- [x] Extract the existing reader body into `readRecoveryEpochFileAtRecoveryRootWithClose`. It rejects missing close callbacks, preserves pinned-directory and relative-child opens, preserves the 9-byte read limit, joins close errors, and retains LIFO close order (child file first, parent directory second).
- [x] Upgrade the Windows `read-recovery-epoch-through-pinned-root` probe to log immediately before and after each real production close callback. The final log now distinguishes a child-handle close stall from a parent-directory close stall.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages$' -count=1 -v -timeout=60s` on the affected Windows Git Bash host and capture the last stage log.
- [ ] Run the focused receipt retry regression and then the full Go test suite after the Windows probe result is known.
- Validation: inspected the exact GitHub commit diffs and verified only the intended reader and Windows test files changed in these two code commits. No local Bash execution or Windows runtime validation is available in this session; do not mark the new probe as passed. CI/Actions remain excluded.


## 2026-12-28 — Verify Windows Recovery Epoch close-error aggregation

- [x] Add `TestWindowsRecoveryEpochReaderCloseErrors` alongside the existing Windows platform tests. It exercises the extracted reader with real file/directory handles and injected close errors, asserts both errors remain discoverable through `errors.Is`, and verifies strict child-before-parent close order.
- [x] Verify that the helper rejects a missing close callback before opening handles.
- [x] Correct import ordering and keep the stage-probe documentation attached to `TestWindowsPinnedDirectoryCloseStages` rather than the new test.
- [ ] Run `go test . -run '^(TestWindowsRecoveryEpochReaderCloseErrors|TestWindowsPinnedDirectoryCloseStages)$' -count=1 -v -timeout=90s` on Windows Git Bash. Then rerun the focused receipt retry regression and full package suite.
- Validation: reviewed the GitHub diffs for the test addition and tidy-up; no local Bash, gofmt, Windows runtime, or cross-build execution was available. Do not treat source inspection as a passing test. CI/Actions remain excluded.


## 2026-12-28 — Complete symmetric close-callback validation and retry local checkout

- [x] Extend `TestWindowsRecoveryEpochReaderCloseErrors` to reject both missing close callbacks (file and directory), covering the symmetric guard paths.
- [x] Verify the new test-only commit changes only `host_argument_platform_windows_test.go`.
- [ ] Execute the Windows close-stage and close-error tests on the affected Windows Git Bash host; the result is still required before changing native handle flags or close behavior.
- [ ] Rerun the focused receipt retry test and full Go suite after Windows diagnosis.
- Validation attempt: the available Linux shell reports Go 1.23.2, but an isolated shallow clone failed because this execution environment cannot resolve `github.com`. No local repository checkout was created, no Go tests were run, and no local user worktree was touched. GitHub remote inspection confirms `main` at `dacbdafabdae93e6d570294111e59e574377218c`. CI/Actions remain excluded.


## 2026-12-28 — Cover Windows Recovery Epoch child-open failure cleanup

- [x] Extend `TestWindowsRecoveryEpochReaderCloseErrors` with a missing-child case. The Windows NTSTATUS translation maps object-name/path-not-found to `os.ErrNotExist`, so the test asserts the original open failure and injected parent-directory close failure are both preserved via `errors.Is`.
- [x] Assert the file close callback is not invoked when the child handle was never opened, while the parent directory close callback still runs exactly once.
- [x] Review `windowsTransactionStoreNTStatusError` and the relative `NtCreateFile` error path to ground the not-exist assertion in the implementation.
- [ ] Run `go test . -run '^TestWindowsRecoveryEpochReaderCloseErrors$' -count=1 -v -timeout=60s` on Windows, then the pinned-directory stage probe, receipt retry regression, and full suite.
- Validation: remote diff/source inspection only. No local test or gofmt execution is available in this session; this test remains unverified until run on Windows. CI/Actions remain excluded.

## 2026-12-28 — Resume iteration and reconcile remote main with available Bash environment

- [x] Recheck the remote branch search for the repository: the matching development branch is `main`; no branch was created, switched, or modified during this inspection.
- [x] Recheck recent commits. Remote `main` is at `30113a453c6169d5fc0954dd79fb3bf8e72bcbcd` (`docs: record Windows epoch open cleanup coverage`), following the Windows Recovery Epoch child-open cleanup regression commit `edc98e634790604f9a9af9b45d6c86c1dbaef166`.
- [x] Re-read the active task ledger and the latest implementation notes. P001 remains the highest-priority active task; P002/P003/P004 remain implemented but not runtime-accepted.
- [x] Reinspect the Unix Recovery Epoch reader and its consolidated test file. Confirmed pinned-root identity validation, descriptor-relative `Openat`, `O_NOFOLLOW|O_NONBLOCK`, regular-file validation, a nine-byte read cap, and FIFO/symlink/boundary regression cases. This is source review, not execution evidence.
- [x] Reinspect the Unix Recovery Lease Marker removal path. Confirmed descriptor-relative opens and `Unlinkat`, plus the documented final same-name replacement window between identity recheck and unlink.
- [x] Reinspect the Windows Recovery Epoch reader and its close-error helper. Confirmed child-before-parent close order, joined close errors, callback validation, and the missing-child cleanup regression in the latest commit.
- [ ] Obtain the user's actual local `git status --short --branch` and `git rev-parse HEAD` after the earlier timed-out pull. The available execution container is at `/`, has no checkout of this repository, and therefore cannot establish the user's local worktree state.
- [ ] Run project tests and cross-builds under Go 1.26. The available Bash environment reports `go1.23.2 linux/amd64`, while `go.mod` requires Go 1.26; do not run or report project tests as valid under this incompatible toolchain.
- [ ] Continue P001 by reconciling the user's Go 1.26.5 Windows Git Bash checkout and collecting the exact targeted test output for the Windows close-stage probe, close-error regression, receipt retry regression, and full suite. Then continue the independent Unix runtime/cross-build acceptance for P002/P003/P004.
- Validation: Bash environment inspection confirmed no repository checkout and Go 1.23.2. Remote GitHub source/commit inspection only; no project test, gofmt, or cross-build was executed. No production source change is claimed. CI/Actions were not inspected.


## 2026-12-28 — Reject non-regular Unix recovery markers before reading

- [x] Reinspect the Unix direct marker reader, pinned-root marker reader, and pinned-root removal path after reviewing their special-file protections.
- [x] Found a validation-order defect: each path opened with `O_NONBLOCK` but performed a bounded read before checking the opened descriptor's file type. Although this prevents the usual FIFO open hang, it can still issue a read against a non-regular device before rejecting it.
- [x] Reorder all three paths to stat and validate the opened descriptor as a regular file (and, where applicable, the expected inode) before reading any bytes.
- [x] Preserve explicit file-close error propagation on every early return, including descriptor-stat failure and non-regular/replaced entries; use `errors.Join` so a nil close error is not formatted as a spurious wrapped error.
- [x] Reuse the existing Unix marker tests for regular files, symlinks, FIFOs, size bounds, and removal identity checks; no test file was added.
- [ ] Run the direct marker reader, root-relative marker reader, removal, and publication regressions on Go 1.26.5 for the affected Unix targets; then run the Unix cross-build matrix and the Windows suite.
- Validation: source-only change review. No local checkout is available and the current Bash environment has Go 1.23.2, so no project tests, gofmt, or cross-build were executed. Do not mark P004 complete until runtime acceptance succeeds. CI/Actions were not inspected.


## 2026-12-28 — Reject Linux recovery FIFO before quarantine read

- [x] Reinspect the Linux-specific `removeRecoveryEntryAtRoot` implementation, distinct from the portable Unix implementation updated in the previous iteration.
- [x] Found the same validation-order issue in the Linux quarantine path: it called `io.ReadAll` immediately after `file.Stat`, and only afterward checked `Mode().IsRegular()`. The descriptor was opened with `O_NONBLOCK`, so FIFO open was nonblocking, but a read was still attempted before rejecting the special file.
- [x] Move the regular-file check directly after descriptor stat and before any content read. Reject non-regular entries without reading, while closing both the child file and pinned directory and preserving both close errors with `errors.Join`.
- [x] Keep the existing Linux stale-marker FIFO regression in `host_argument_platform_linux_test.go`; it already verifies that stale cleanup rejects and preserves a FIFO entry. No new test file was created.
- [ ] Run the Linux stale-marker FIFO, same-content replacement/quarantine, and marker reader regressions on Go 1.26.5, then the full suite and Unix cross-build matrix.
- Validation: source review and GitHub commit only. No local repository checkout is available in this Bash environment; Go 1.23.2 does not satisfy the repository's Go 1.26 requirement. No tests, gofmt, or cross-builds were executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve close failures in the portable receipt journal reader

- [x] Reinspect Linux, Unix, and fallback receipt journal readers alongside their existing tests.
- [x] Confirm Linux and supported Unix readers already use named return errors and join deferred file-close failures into the returned error.
- [x] Found that the portable fallback reader (build constraint !linux && !aix && !darwin && !dragonfly && !freebsd && !netbsd && !openbsd && !solaris) used a bare defer file.Close(), silently discarding close failures on successful reads and on earlier error returns.
- [x] Change the fallback reader to named return values and join a contextual close error using errors.Join, preserving the primary read/stat/identity error while making close failures observable.
- [x] Keep the existing portable regular-file and directory-rejection tests in the current test file; no test-file fragmentation.
- [ ] Run portable reader tests on Go 1.26.5 for Windows and at least one other fallback target, then run the receipt journal regression group and full suite.
- Validation: source inspection and remote commit only. No local project checkout is available in this Bash environment; installed Go is 1.23.2 while the module requires Go 1.26. No tests, gofmt, or cross-builds were executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve portable recovery epoch reader close failures

- [x] Extend the cross-platform close-error audit from receipt journals to the shared recovery epoch counter reader.
- [x] Found the non-Linux recovery epoch reader used a bare defer file.Close(), discarding close failures after a successful read and when an earlier validation/read error was returned.
- [x] Use named return values and errors.Join with a contextual close error, preserving the primary operation error.
- [x] Keep existing recovery epoch reader tests and platform-specific tests; no test-file fragmentation.
- [ ] Run recovery epoch reader regressions on Go 1.26.5 across Linux, Windows, and a supported Unix target; run relevant receipt/recovery tests and full suite.
- Validation: source inspection and remote commit only. No local project checkout is available in this Bash environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. No tests, gofmt, or cross-builds were executed. CI/Actions were not inspected.


## 2026-12-28 — Validate fallback recovery epoch entry names

- [x] Compare recovery epoch entry-name validation across Linux, Windows, supported Unix, and portable fallback readers.
- [x] Found the fallback reader joined the caller-supplied name to the root without applying the shared single-entry-name validator used by the other platform implementations. A traversal or absolute path could therefore escape the intended recovery root.
- [x] Apply validateHostArgumentTransactionStoreEntryName before root validation and pathname construction.
- [x] Add fallback-build-tagged regression coverage for empty, dot, dot-dot, parent traversal, absolute path, and valid regular-file reads.
- [ ] Run the fallback reader tests on Go 1.26.5 for an applicable fallback target, plus Linux/Windows/Unix recovery epoch suites and full tests.
- Validation: source inspection and remote commits only. No local project checkout is available in this Bash environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. Tests, gofmt, and cross-builds were not executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve fallback transaction-store reader close failures

- [x] Audit the compatibility transaction-store reader after the receipt journal and recovery epoch close-error fixes.
- [x] Found both the opened entry handle and pinned directory handle were closed with bare deferred Close calls, discarding close failures on success and on early error returns.
- [x] Convert the limited reader to named returns and join contextual file-close and directory-close errors; defer order preserves entry-before-directory close.
- [x] Add fallback-build-tagged tests for regular-file reads, invalid/escaping names, and directory rejection.
- [ ] Run fallback reader tests on a supported fallback target with Go 1.26.5; run reader regressions for Linux, Windows, Unix, and full suite.
- Validation: remote source review and commits only. No local checkout is available in this environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. No tests, gofmt, or cross-builds were executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve portable transaction-store directory close failures

- [x] Audit non-Linux/non-Windows transaction-store directory lifecycle across open, enumeration, portable publication, and directory-sync preparation.
- [x] Found identity-check error paths and the enumeration/publication/sync helpers discarded directory-handle Close failures.
- [x] Join close errors with the primary identity/stat/read errors; make publication and sync preparation abort if the validated directory handle cannot be closed cleanly.
- [x] Keep the documented pathname check-to-use limitation unchanged; this change improves error observability and does not claim to remove portable races.
- [ ] Run applicable Unix and fallback-target directory/store tests on Go 1.26.5, followed by the full suite.
- Validation: remote source review and commit only. No local project checkout is available in this environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. Tests, gofmt, and cross-builds were not executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve fallback recovery epoch temp cleanup failures

- [x] Audit portable Recovery Epoch publication and failure cleanup.
- [x] Found the fallback cleanup closure discarded temporary-file Close and Remove errors on chmod/write/sync failures; rename failure also discarded removal errors.
- [x] Track close/publication state and join contextual close/removal failures into the named return error without double-closing an already-closed handle.
- [x] Preserve the published epoch when directory sync fails, report the sync failure explicitly, and avoid treating a post-rename file as an unpublished temp.
- [x] Add fallback-build-tagged regression coverage injecting directory-sync failure and checking the published epoch bytes and absence of leftover temp files.
- [ ] Run applicable Unix and fallback-target Recovery Epoch writer/reader suites on Go 1.26.5, then the full suite.
- Validation: remote source review and commits only. No local project checkout is available in this environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. Tests, gofmt, and cross-builds were not executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve recovery gate acquisition close failures

- [x] Verify the Recovery Epoch increment call site: `Acquire` holds the per-operation cross-process recovery gate from before the current-owner check through epoch allocation and marker publication, so concurrent acquisitions for the same operation are serialized; the writer is not independently callable as a lease-store transaction.
- [x] Audit recovery-gate acquisition failure paths and found opened gate handles were closed with ignored errors after context cancellation, lock failure, and identity validation failure.
- [x] Join contextual gate-file close failures with the primary acquisition error on every post-open failure path, including cancellation while waiting for the OS lock.
- [x] Re-fetch and inspect the modified acquisition function; no ignored `_ = file.Close()` remains in that function.
- [ ] Run recovery lease/gate regression tests and the full suite on Go 1.26.5. Fault-injected close-error coverage remains desirable if a deterministic close seam can be added without broadening production API surface.
- Validation: remote source review and commits only. No local project checkout is available in this environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. Tests, gofmt, and cross-builds were not executed. CI/Actions were not inspected.
 -count=1 -v -timeout=120s` (exit 0).
- [x] User-reported Go 1.26.5 Windows isolated atomic-host-boundary fencing regression passed: `go test . -run '^TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary
- [ ] Run the isolated production Recovery Epoch reader close probe: `go test . -run '^TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root$' -count=1 -v -timeout=60s`; preserve the final stage log.
- [x] Harden the Windows Recovery Epoch reader's close-error handling: both child-file and parent-directory `Close()` failures are now joined into the returned error, matching adjacent pinned-root readers; close order remains child before parent.
- [x] Harden the Unix Recovery Epoch reader and portable Unix Receipt Journal reader to join child-file close failures into their returned errors; the Unix Epoch reader also reports pinned-root directory close failures. Child-before-parent close ordering and bounded reads are preserved.
- [x] Extend close-error propagation to the Unix transaction-store reader (child file and pinned directory), Recovery Lease Marker root reader (pinned directory), and descriptor-relative marker publisher (pinned directory).

## Active task ledger

| ID | Priority | Module | Status | Progress |
|---|---|---|---|---:|
| P001 | P1 | Local toolchain / Git validation | 部分解除阻塞 | 40% |
| P002 | P1 | Receipt Journal readers | 进行中 | 80% |
| P003 | P1 | Recovery Epoch reader | 进行中 | 80% |
| P004 | P1 | Recovery Lease Marker publish/read/removal | 进行中 | 91% |

- **P001 — Restore a verifiable local Go 1.26 Bash environment.** Goal: inspect the post-timeout local branch/worktree without overwriting user changes and execute project validation. Acceptance: local branch is confirmed as `main`; worktree ownership is understood; Go 1.26.5 is available; relevant tests and builds report real Bash exit codes. Go 1.26.5 is confirmed on the user's Windows host, but the local branch/worktree and full-suite result remain unreported. The assistant execution container is not a repository checkout and has Go 1.23.2 only.
- **P002 — Harden Receipt Journal reads on Unix.** Goal: reject symlink/special-file substitution without blocking while retaining bounded frame validation. Acceptance: Linux and portable Unix regular-file, symlink, FIFO, frame-boundary and corruption tests pass; Unix cross-builds pass. Implementation and regression tests are present; runtime validation remains outstanding.
- **P003 — Harden Recovery Epoch reads on Unix.** Goal: open the epoch entry relative to a verified directory descriptor, reject final-component symlinks and special files without blocking, and retain the nine-byte corruption-detection bound. Acceptance: regular-file, symlink, FIFO, nine-byte-bound and epoch high-water tests pass on supported Unix targets; cross-builds pass. Implementation and targeted regression tests are present; runtime validation remains outstanding.
- **P004 — Harden Recovery Lease Marker publication, reads, and removal on Unix.** Audit JSON is now decoded fail-closed: duplicate keys (including case-folded aliases), unknown fields, and trailing JSON are rejected; dedicated parser regressions added. Runtime acceptance remains outstanding. Goal: reject symlink and special-file substitution without blocking, retain the 64 KiB size cap, use pinned-root operations where the target API supports them, and preserve no-replace publication semantics. Acceptance: direct/root-relative publish, read, and removal tests cover regular files, symlinks, FIFOs, size bounds, same-content entry replacement, root replacement, and existing-final-name collisions; full Windows suite and Unix cross-builds pass. Darwin, DragonFly, FreeBSD, NetBSD, and OpenBSD use descriptor-relative `Linkat` publication. AIX and Solaris do not expose `Linkat` in `x/sys/unix v0.28.0`, so their publication remains on the existing path-based no-replace fallback; this is an explicit platform security limitation, not equivalent root-replacement protection. Unix removal still has a final same-name race between identity recheck and `unlinkat`; runtime validation remains outstanding.

Progress snapshot: 4 active tasks; 0 completed, 4 in progress; mean task progress 72.5%; most recent implementation iteration 2026-12-28. Progress is implementation-stage only; no task is marked complete until runtime acceptance tests pass.

## 2026-12-28 — Reconcile stale lease Release assertion with fencing contract

- [x] Record user-reported `go test ./... -json -timeout=300s` result: exit 1 after the 5-minute package timeout. `TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary` expected `owner1.Release()` to succeed after epoch 2 had superseded epoch 1, but production correctly returned `ErrHostArgumentTransactionMutationReceiptStaleEpoch`.
- [x] Cross-check `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover`, which already requires the predecessor's `Release()` to return the same stale-epoch error while preserving the successor marker. Updated the earlier atomic-host-boundary test to assert the same contract; no production fencing behavior was weakened.
- [x] User-reported Windows Go 1.26.5 Bash result: `go test . -run '^TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary$' -count=1 -v -timeout=60s` passed (exit 0).
- [ ] Re-run the full package suite with a test timeout comfortably above 5 minutes and an outer command timeout that also exceeds it. The user's command wrapper previously reported its own timeout at 5m15s, so a longer Go `-timeout` alone will not help unless the outer execution limit is raised too.
- [x] Review the Windows recovery-gate open path and the existing cancellation regressions. The production opener performs synchronous `NtCreateFile` before the caller's post-open context check; the cancellation-during-open test exercises a deliberately blocked injected opener, not a blocked native filesystem syscall. The reported stack identifies the syscall active at the package alarm, but because the test had just started (`0s`) it does not prove the native open itself hung. Do not alter gate semantics until the second test is run alone with a dedicated timeout and its own elapsed-time/stack evidence.
- Validation: test assertion change committed as `6670fe9`; no test execution occurred in the assistant environment.

## 2026-12-28 — Make Recovery Lease Marker publication platform-API aware

- [x] Audit the complete marker lifecycle after the read/remove hardening. Publication still used `publishRecoveryLeaseMarkerAtRootWithOps` with joined pathnames on every non-Linux/non-Windows Unix target, so the root could be replaced between validation and link creation.
- [x] Add a descriptor-relative Unix publisher for Darwin, DragonFly, FreeBSD, NetBSD, and OpenBSD. It opens and verifies the root directory, creates the private temp entry with `openat(O_CREAT|O_EXCL|O_NOFOLLOW)`, writes and syncs the inode, publishes with no-replace `Linkat`, unlinks the private name relative to the same directory descriptor, and syncs the directory when the platform reports support.
- [x] Narrow the `Linkat` implementation build constraint to the five targets that actually expose `unix.Linkat` in `golang.org/x/sys v0.28.0`.
- [x] Add an AIX/Solaris-specific publisher that retains the existing no-replace path-based fallback. Source inspection found `Openat` and `Unlinkat` declarations but no `Linkat` wrapper for AIX or Solaris in this dependency version; do not make unsupported API calls or claim equivalent root-path race protection on these two targets.
- [x] Add regression tests for successful publication, temp-name cleanup, existing final-name no-replace behavior, and rejection of a replaced root identity.
- [ ] Execute the marker publish/read/remove regressions, full Windows suite, and the seven-target Unix cross-build matrix under Go 1.26.5. The user's last reported command only confirmed `go version`; no project test result has been supplied for these commits.
- Security boundary: descriptor-relative publication is implemented only where `Linkat` is available. AIX/Solaris retain a documented pathname fallback. Descriptor-relative removal still has a final same-name replacement window before `unlinkat`. CI/Actions were not inspected.

## 2026-12-28 — Pin the Unix Recovery Lease Marker root during removals

- [x] Audit the removal path separately from the root-relative reader. The existing `removeRecoveryEntryAtRoot` lived in the generic `!linux && !windows` fallback and used joined pathnames plus `os.Remove`, so Unix root-path replacement could redirect the final unlink despite the newly pinned read path.
- [x] Narrow `host_argument_transaction_recovery_lease_marker_root_fallback.go` to non-Linux/non-Windows/non-listed-Unix targets.
- [x] Add `host_argument_transaction_recovery_lease_marker_remove_unix.go`. It opens and identity-checks the root directory, uses `openat` with `O_NOFOLLOW|O_NONBLOCK` to inspect the entry, verifies inode identity and exact bounded contents, revalidates the root pathname, reopens the entry relative to the pinned directory, and unlinks through `unlinkat`.
- [x] Add deterministic tests for a root replacement after the initial metadata check and a same-content entry replacement. The root replacement must not redirect deletion into the replacement directory; the same-content replacement must not be mistaken for the originally inspected inode.
- [x] Inspect `golang.org/x/sys v0.28.0` Unix syscall declarations: `Openat` and `Unlinkat` are declared for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris. This is source/API inspection only, not cross-compilation.
- [ ] Run the new removal regressions and the complete Unix reader/epoch/receipt test matrix with Go 1.26.5; run the full Windows suite and Unix cross-builds. No tests were executed by the assistant in this iteration.
- Security boundary: descriptor-relative `unlinkat` prevents root pathname replacement from redirecting the operation. A final same-name replacement can still race between the last identity check and `unlinkat`; this fallback therefore retains the trusted, owner-controlled recovery-directory assumption and does not claim an atomic inode-bound unlink. CI/Actions were not inspected.

## 2026-12-28 — Pin the Unix Recovery Lease Marker root during reads

- [x] Inspect the portable `readRecoveryLeaseMarkerAtRoot` path: it validated the root pathname and then reopened the marker by a joined pathname, leaving a root-directory replacement window between validation and entry open.
- [x] Remove the generic pathname-based root-read implementation from `host_argument_transaction_recovery_lease_marker_root_fallback.go` while retaining its portable removal fallback.
- [x] Add `host_argument_transaction_recovery_lease_marker_root_unix.go`: open the store directory, compare the opened directory identity to the expected root, then use `unix.Openat(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; reject non-regular files and retain the 64 KiB bound.
- [x] Preserve the pathname-based root-reader fallback for JS/WASI and other non-Linux/non-Windows/non-Unix targets in `host_argument_transaction_recovery_lease_marker_root_other.go`; the Unix split must not leave those build targets without an implementation.
- [x] Extend the existing Unix marker reader test file with root-relative regular-file, symlink, and FIFO cases; keep tests consolidated within the same module test file.
- [ ] Validate direct and root-relative marker tests on Go 1.26.5 for supported Unix targets and run the full Windows suite. No tests were executed by the assistant in this iteration.
- Verification boundary: implementation and regression tests are committed; compile/runtime success remains unverified. CI/Actions were not inspected.

## 2026-12-28 — Harden portable Unix Recovery Lease Marker reads

- [x] Record the user-reported toolchain: `go1.26.5 windows/amd64`. This confirms Go 1.26 is available on the user's Windows host; it does not establish that the full suite passed or that Unix cross-builds ran.
- [x] Inspect `host_argument_transaction_recovery_lease_marker_read_other.go`: its `Lstat` then `OpenFile` sequence lacked `O_NOFOLLOW` on Unix. A raced symlink could be followed; a raced FIFO was not covered by a portable Unix-specific regression.
- [x] Narrow the generic marker-reader build constraint so AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris select a dedicated Unix implementation while Windows retains the generic implementation.
- [x] Add `host_argument_transaction_recovery_lease_marker_read_unix.go`: preserve the invocation-scoped post-Lstat test hook and identity/size checks, but open with `unix.Open(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; inspect the opened descriptor and reject non-regular files before accepting up to 64 KiB.
- [x] Add `host_argument_transaction_recovery_lease_marker_read_unix_test.go` for exact/over-limit reads, symlink rejection, and FIFO nonblocking behavior.
- [ ] Run the Windows full suite under the user's Go 1.26.5 environment, then run Unix tests and the seven-target Unix cross-build matrix. No test command has been executed by the assistant in this iteration.
- Verification boundary: implementation and tests are committed; source inspection does not establish compilation or runtime success. CI/Actions were not inspected.

## 2026-12-28 — Fix duplicate portable receipt symlink test declaration

- [x] Record the user-reported `go test ./... -json -timeout=300s` compile failure: `TestPortableReceiptJournalReaderRejectsSymlink` was declared both in `host_argument_test.go` and `host_argument_transaction_mutation_receipt_read_other_test.go`; package compilation stopped before running tests (zero failing test cases).
- [x] Keep the existing cross-platform symlink regression in `host_argument_test.go` (it skips Linux, where the portable pathname reader is not used).
- [x] Remove only the duplicate declaration from `host_argument_transaction_mutation_receipt_read_other_test.go`; retain its regular-file and directory rejection coverage.
- [ ] Re-run `go test ./... -json -timeout=300s` under the project's Go 1.26 toolchain and inspect the full JSON output for subsequent compile/runtime failures. The fix is committed remotely, but no local Bash execution is available in this assistant container.
- Verification boundary: this resolves the specific duplicate symbol visible in the supplied compiler diagnostic by source inspection; it is not a test pass. CI/Actions were not inspected.

## 2026-12-28 — Harden portable Unix Recovery Epoch reads

- [x] Re-read the current portable epoch fallback and confirm it still performs pathname-based checks before a potentially blocking open; the fallback read cap is applied only after open succeeds.
- [x] Add `host_argument_transaction_mutation_batch_recovery_epoch_read_unix.go`: open the verified store directory, compare its descriptor identity with the expected root, then use `unix.Openat(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; reject non-regular descriptors before reading at most nine bytes.
- [x] Narrow `host_argument_transaction_mutation_batch_recovery_epoch_read_fallback.go` so the Unix implementation owns AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris targets while Linux and Windows keep their existing specialized implementations.
- [x] Add `host_argument_transaction_mutation_batch_recovery_epoch_read_unix_test.go` covering regular-file reads and the nine-byte bound, symlink rejection, and nonblocking FIFO rejection. The test uses the existing x/sys Unix dependency; no unrelated production abstraction was introduced.
- [ ] Run the new Unix epoch tests, receipt reader tests, epoch high-water/corruption tests, and Go 1.26 cross-builds on all affected targets. No Bash test command ran because this execution container has no checkout and only Go 1.23.2.
- Verification boundary: source edits were committed to `main`; implementation and tests have not been compiled or executed here. Do not report tests as passing. CI/Actions were not inspected.


## 2026-12-28 — Implement nonblocking Unix receipt journal open

- [x] Reconfirm `main` as the only branch used for this iteration. Existing non-main branches were left untouched.
- [x] Replace the Unix receipt-reader path's `Lstat` + blocking `os.Open` sequence with `unix.Open(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; inspect the opened descriptor and reject non-regular files before reading the bounded journal frame.
- [x] Scope the generic pathname reader to targets outside the Unix build-tag set, so Unix targets select the nonblocking implementation while Linux retains its existing specialized implementation.
- [x] Reuse the existing `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking` in `host_argument_transaction_mutation_receipt_read_other_unix_test.go`; no new test file was created.
- [ ] Run the FIFO regression, receipt frame/corruption tests, and cross-builds for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris using Go 1.26. The existing regression is present but has not been executed in this environment.
- [ ] Review whether the same portable fallback risk in Recovery Epoch warrants a corresponding capability split after receipt-reader validation.
- Verification boundary: source changes are committed; no Bash test, vet, or cross-build ran. Do not report the regression as passing. CI/Actions were not inspected.


## 2026-12-28 — Recheck remote main and strengthen stale-lease handoff evidence

- [x] Reconfirm the remote default branch is `main`; branch listing also shows an existing `test/gosub-three-level-loop-boundaries` branch. Leave it untouched; all ongoing work remains restricted to `main`. Latest reviewed code/test change remains `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`.
- [x] Inspect commit `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`: it strengthens `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` to require the precise `ErrHostArgumentTransactionMutationReceiptStaleEpoch` from the predecessor's `Release()`, and compares successor marker bytes before/after the stale release before validating the successor lease. This is test-only; no production behavior changed in that commit.
- [x] Re-read the updated integration test in `host_argument_test.go` and confirm its assertions cover durable receipt state/epoch, stale predecessor Save rejection, exact stale Release classification, byte-for-byte successor marker preservation, and successor lease validity.
- [ ] Execute `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` and adjacent lease lifecycle tests on Go 1.26 in the supported Bash environment. Source inspection is not a test pass.
- [ ] Keep the Go 1.26 environment gate open: this execution environment has Go 1.23.2, no repository checkout, and DNS resolution for `github.com` fails. A direct Bash `git ls-remote` attempt exited 128 with `Could not resolve host: github.com`; do not claim local Git status, tests, or commits.
- [ ] Resume with the active validation sequence above once a Go 1.26 checkout is available. Do not make production changes without a reproducible defect and runtime evidence.
- Verification boundary: no project test or vet command ran in this iteration. CI/Actions were not inspected.

---

## 2026-12-28 — Audit file-backed recovery lease release fencing

- [x] Recheck repository metadata: default branch is `main`; the remote branch listing contains `main` and an existing `test/gosub-three-level-loop-boundaries`. Do not create, switch to, modify, or delete the latter; this workflow remains on `main`.
- [x] Review `host_argument_transaction_mutation_batch_recovery_lease.go` acquisition and release paths. Acquisition checks for an existing marker before allocating a fencing epoch, allocates the epoch before marker publication, publishes with no-replace semantics, and syncs the directory before returning the lease.
- [x] Review `fileHostArgumentTransactionMutationBatchRecoveryLease.Release`: it serializes through the operation gate; distinguishes an unexpected missing marker from a same-call unlink awaiting directory-sync retry; validates a changed marker as a newer owner only when identity fields match and the successor epoch is greater; refuses to remove a changed marker; and marks the lease released only after directory sync succeeds.
- [x] Cross-check the existing takeover regression in `host_argument_test.go`: stale predecessor Release must return the stale-epoch sentinel, leave successor marker bytes unchanged, and leave the successor lease valid.
- [ ] Execute the takeover regression plus missing-marker, directory-sync retry, stale-cleanup audit, and concurrent Release lifecycle tests with Go 1.26. Static source review is not runtime verification.
- [ ] Environment gate remains open: this Bash environment has Go 1.23.2, no local checkout, and failed GitHub DNS resolution. No project test, vet, or build ran in this iteration.
- Review outcome: no reproducible production defect established; do not change lease implementation without runtime evidence. CI/Actions remain excluded.

---

## 2026-12-28 — Review fencing-epoch readers and platform implementations

- [x] Inspect the Linux epoch reader and writer in `host_argument_transaction_mutation_batch_recovery_epoch_read_linux.go` and `host_argument_transaction_mutation_batch_recovery_epoch_write_linux.go`. Directory-relative `openat` uses `O_NOFOLLOW|O_NONBLOCK`, verifies regular-file type before reading, and caps the counter read at nine bytes; publication stages and syncs the eight-byte counter before rename and directory sync.
- [x] Inspect Windows epoch reader: it opens relative to the verified store directory, rejects directory/reparse attributes and non-regular handles, and limits reads to nine bytes.
- [x] Identify an additional portable-fallback hardening target in `host_argument_transaction_mutation_batch_recovery_epoch_read_fallback.go` / `host_argument_transaction_mutation_batch_recovery_epoch_write_fallback.go`: the reader performs `Lstat` followed by blocking pathname `Open`, then `SameFile`; a hostile replacement with a FIFO between those calls can block before descriptor validation. The fallback does cap bytes after opening, but that does not prevent the open-time race.
- [ ] Add a deterministic, bounded regression for epoch-reader path replacement where supported, and evaluate a platform-safe nonblocking/no-follow fallback or explicitly document the residual race on platforms without such primitives. Do not claim the Lstat/Open check removes the race.
- [ ] Run epoch corruption, symlink, FIFO, and high-water persistence tests on native Go 1.26 targets, including the portable fallback target.
- Review outcome: Linux and Windows reader paths appear bounded and reject special files based on source inspection; portable fallback retains a check-to-open race. No production edit made because target-platform reproduction and validation are unavailable in this environment. CI/Actions remain excluded.

---

## 2026-12-28 — Tighten portable epoch-reader regression scope

- [x] Inspect the existing `TestRecoveryEpochReadUsesOpenedRootAndRejectsSymlink` and `TestRecoveryEpochReadRejectsReplacementRootIdentity` coverage in `host_argument_test.go`: they verify regular-file reads, symlink rejection, and replacement-root identity, but do not exercise FIFO/special-file substitution or the Lstat-to-open race.
- [x] Confirm the generic `readRecoveryEpochFile` implementation uses `os.Lstat`, then blocking `os.Open`, then descriptor `Stat`/`SameFile`, and only afterward performs a 9-byte bounded read. Therefore the size bound does not mitigate a FIFO blocking during `Open`.
- [x] Distinguish the platform paths: Linux and Windows route through their own descriptor-relative implementations; the `!linux && !windows` path delegates to the generic pathname reader. The concern is specifically the portable fallback and any other caller of the generic helper, not the Linux/Windows specialized reader.
- [ ] Add a fallback-target FIFO test that runs the reader in a subprocess with a hard timeout (avoid leaking a permanently blocked goroutine); include replacement-race coverage if a deterministic injection seam can be introduced without weakening production behavior.
- [ ] Decide per supported fallback OS whether a native nonblocking/no-follow implementation can be provided; otherwise document the residual race as a platform limitation rather than asserting that `Lstat`/`SameFile` closes it.
- Validation status: source inspection only; no Go 1.26 runtime tests or cross-builds executed in this environment. CI/Actions remain excluded.

---

## 2026-12-28 — Review portable WAL snapshot-open race coverage

- [x] Inspect the portable WAL fallback in `host_argument_transaction_registry_wal_fs_other.go`: `openHostArgumentTransactionWALSnapshotWithHook` performs `Lstat`, then blocking `os.Open`, then descriptor/path identity checks. As with the epoch fallback, the later `SameFile` checks cannot prevent a FIFO substituted between the first two operations from blocking in `Open`.
- [x] Inspect `host_argument_transaction_registry_wal_other_test.go`: deterministic regular-file replacement tests exist for WAL and snapshot opens, but no FIFO replacement test currently exercises the snapshot-open boundary.
- [x] Inspect `host_argument_transaction_registry_wal_unix_fallback_test.go`: it already covers FIFO replacement during snapshot-temp cleanup using `O_NONBLOCK`; that is a separate path and does not cover portable snapshot opening.
- [ ] Add a subprocess-bounded FIFO replacement regression for `openHostArgumentTransactionWALSnapshotWithHook` on a target using `host_argument_transaction_registry_wal_fs_other.go`; preserve the existing deterministic regular-file replacement test.
- [ ] Evaluate whether each remaining fallback target can use a platform-specific nonblocking/no-follow open primitive. Do not change the shared fallback to a platform-specific syscall without build-tag isolation and native target validation.
- Validation status: source/test inspection only; no Go 1.26 test or cross-build executed. CI/Actions remain excluded.

---

## 2026-12-28 — Refine fallback FIFO scope and existing test patterns

- [x] Recheck build constraints before generalizing the WAL snapshot finding: `host_argument_transaction_registry_wal_fs_other.go` is selected only when the target is not Linux, Windows, Darwin, FreeBSD, OpenBSD, NetBSD, DragonFly, AIX, or Solaris. Darwin/BSD/AIX/Solaris have dedicated descriptor-relative snapshot readers; the pathname fallback finding must not be attributed to those targets.
- [x] Confirm the recovery epoch reader fallback is broader (`!linux && !windows`) and therefore remains a separate, wider portability concern than the WAL snapshot fallback.
- [x] Inspect the existing Unix receipt-journal FIFO regression in `host_argument_transaction_mutation_receipt_read_other_unix_test.go`: it uses a bounded wait and opens a FIFO writer after timeout to release a potentially blocked reader before failing. This is a useful cleanup pattern, but it is not a subprocess hard-timeout test and does not exercise WAL/epoch snapshot paths.
- [x] Resolve the WAL `fs_other` target set using `go tool dist list` plus Go build-tag aliases: after Android→Linux, iOS→Darwin, and illumos→Solaris matching, the remaining targets are `js`, `plan9`, and `wasip1`. These do not provide a POSIX named-pipe test target; do not add an inapplicable FIFO regression to this fallback. Preserve deterministic regular-file replacement coverage instead.
- [ ] For the broader epoch fallback, split Unix-like targets from non-Unix targets if introducing `O_NONBLOCK|O_NOFOLLOW` via `x/sys/unix`; preserve a portable implementation for targets without those flags and state its limits.
- Validation status: build-tag and source inspection only; no Go 1.26 native test or cross-build executed. CI/Actions remain excluded.

---

## 2026-12-28 — Correct WAL fallback FIFO target assumptions

- [x] Use Bash `go tool dist list` and `go help buildconstraint` to resolve implicit GOOS aliases: Android also matches Linux, iOS also matches Darwin, and illumos also matches Solaris.
- [x] Derive the actual `host_argument_transaction_registry_wal_fs_other.go` target set from its build constraint: among the listed GOOS values, only `js`, `plan9`, and `wasip1` remain. The earlier suggestion to target illumos for this fallback was incorrect because illumos selects the Solaris implementation.
- [x] Correct the active queue: do not add a POSIX FIFO regression to the WAL `fs_other` target set. Keep its deterministic regular-file replacement coverage; prioritize FIFO tests for the broader epoch fallback only on Unix-like targets that can create named pipes.
- [ ] Split the epoch fallback by supported OS capability and add a FIFO-safe reader implementation for applicable Unix targets; retain an explicit conservative fallback for targets without the required open flags/APIs.
- Validation boundary: only Go toolchain metadata/build-tag resolution was run under local Go 1.23.2. No repository checkout, project test, cross-build, or production edit. Go 1.26 environment gate remains open; CI/Actions excluded.

---

## 2026-12-28 — Identify an existing Unix FIFO regression failure in receipt reading

- [x] Re-read `host_argument_transaction_mutation_receipt_read_other.go`: its `!linux` implementation performs `Lstat` followed by blocking `os.Open`, then validates descriptor identity. A FIFO substituted before/during the open can block before the later checks.
- [x] Re-read `host_argument_transaction_mutation_receipt_read_other_unix_test.go`: `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking` runs that reader against a FIFO and waits two seconds. On timeout it opens a writer to release the blocked reader, then calls `t.Fatal`. Thus the test is a failure detector, not evidence that the current reader passes; source inspection predicts a failure on FIFO-capable targets selecting the `!linux` reader.
- [x] Confirm the existing Unix test's target set (`aix || darwin || dragonfly || freebsd || netbsd || openbsd || solaris`) and that the repository already depends on `golang.org/x/sys/unix`. Existing Darwin/BSD/AIX/Solaris WAL implementations demonstrate descriptor-relative `openat` and nonblocking/no-follow flags on several of those targets, but do not by themselves prove every Unix target's exact API availability.
- [x] Reconfirm the Recovery Epoch fallback has the same Lstat-to-blocking-Open weakness, with broader `!linux && !windows` selection; its generic helper additionally caps the read at nine bytes only after open succeeds.
- [ ] Fix the Unix receipt reader with a platform-scoped nonblocking/no-follow open, validate regular-file type before reading, and retain the existing frame-size validation. Keep a separate conservative reader for targets without those primitives.
- [ ] Apply the same capability split to Recovery Epoch reader; use directory-relative open where supported and preserve the nine-byte bound.
- [ ] Run `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking`, receipt corruption/frame-boundary tests, and epoch symlink/FIFO/high-water tests natively on Go 1.26 for each affected target. Do not mark these tests passing from static inspection.
- Finding classification: deterministic source-level defect in the current Unix receipt reader/test contract; runtime test has not been executed in this environment. No production code changed in this review because no Go 1.26 checkout/native Unix runner is available. CI/Actions excluded.

---

## Latest source-review notes (2026-12-28)


### 2026-12-28 — Recheck Windows root-relative recovery-gate open and timeout coverage

- [x] Re-read `openWindowsRecoveryGateAtRoot`: it pins the verified root directory handle, uses relative `NtCreateFile` with `FILE_OPEN_REPARSE_POINT` and no delete sharing, then verifies the returned handle is a regular non-reparse disk file. Existing-entry handling is an exclusive `FILE_CREATE` followed by `FILE_OPEN` on the name-collision path; it does not block on the package-local semaphore while the OS lock is held.
- [x] Re-read `acquireHostArgumentTransactionMutationBatchRecoveryGateWithOpener`: local semaphore wait is context-selectable; the native open itself is synchronous and has no cancellation primitive in this wrapper; after open, cancellation is checked before attempting the nonblocking OS lock and again after lock/identity validation.
- [x] Confirm existing coverage includes root replacement rejection, regular gate creation, root-relative competing-process serialization, and injected opener/validation cancellation cleanup. The injected opener test does not establish cancellation of a blocked native `NtCreateFile` call.
- [x] Review conclusion: no deterministic source-level deadlock was established. The reported stack's `0s` elapsed time remains consistent with the suite-wide timeout firing as this test began. Do not add an async goroutine wrapper around the native open: without a cancellable kernel operation that could leak a blocked goroutine and file/root handles.
- [ ] Obtain isolated Go 1.26.5 Windows results for `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` and `TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary`; if the former still hangs, capture its own timeout stack and elapsed time before changing native gate behavior.
- Validation: GitHub source review only. No local checkout, Windows runtime, Go 1.26.5 execution, or cross-build was available in this session. CI/Actions remain excluded.


### 2026-12-28 — Verify ambiguous recovery-lease publication failure contract

- [x] Re-read `TestRecoveryLeaseAcquireUsesInjectedDirectorySyncBoundary` and the `Acquire` publication sequence. The existing contract intentionally returns no lease when the post-publication directory sync fails, while retaining the visible marker: the sync result is ambiguous, so the store must fail closed rather than silently roll back ownership state.
- [x] Confirm the regression test requires explicit, externally verified stale-owner cleanup before that marker can be reclaimed. This is deliberate crash-safety behavior, not an orphan that may be automatically deleted or a safe case for Acquire to return a lease alongside an error.
- [x] Confirm the epoch sync-failure regression separately consumes the uncertain epoch and ensures the next acquisition advances to the next value instead of reusing it.
- [ ] Keep native Go 1.26.5 execution of the lease publication, epoch high-water, and Windows takeover regressions as an open validation gate; source inspection does not establish runtime success.
- Validation: existing test and production source reviewed on GitHub; no code changed and no test executed in this session. CI/Actions remain excluded.


### 2026-12-28 — Bind lease release authorization to an intact stale-cleanup audit

- [x] Re-read the release path: when the active marker is absent, a lease object may complete release only after finding a verified stale-cleanup audit bound to the exact original marker digest and operation identity.
- [x] Add `TestRecoveryLeaseReleaseRejectsTamperedStaleCleanupAudit`: acquire a lease, perform explicitly verified stale cleanup, alter the persisted audit's marker digest, and assert that the old lease's `Release` fails with the stale-epoch error instead of accepting the altered evidence.
- [ ] Run this regression together with `TestVerifiedStaleLeaseCleanupWaitsForInFlightReceiptPublication`, `TestMutationBatchRecoveryLeaseReleaseRejectsUnexpectedMissingMarker`, and the two Windows takeover/fencing regressions on Go 1.26.5.
- Validation: test added by source update only; it has not been executed in this environment. No claim of test success. CI/Actions remain excluded.


### 2026-12-28 — Reject ambiguous stale-cleanup audit JSON

- [x] Re-read the cleanup-audit reader and compare its decoder with the lease-marker decoder. The marker decoder rejects duplicate keys, unknown fields, and trailing JSON, but cleanup audits used permissive `json.Unmarshal`, which silently accepts duplicate keys and unknown fields.
- [x] Add a dedicated strict cleanup-audit decoder. It rejects duplicate keys (including case-insensitive aliases accepted by encoding/json), non-object roots, trailing JSON, and unknown fields before returning audit evidence.
- [x] Route stale-cleanup audit verification through the strict decoder; malformed evidence now fails closed rather than being interpreted using encoding/json's last-key-wins behavior.
- [x] Add focused regressions for valid audit JSON, duplicate keys, case-insensitive duplicate aliases, unknown fields, and trailing JSON in the existing consolidated `host_argument_test.go`.
- [ ] Execute the focused decoder and stale-cleanup release regressions under Go 1.26.5, followed by the relevant lease tests and full package suite. This environment has no repository checkout and cannot run the required native Windows validation.
- Validation: source and test changes committed directly to `main`; no local Bash test was run. CI/Actions remain excluded.


### 2026-12-28 — Record Windows Recovery Lease Release timeout after publisher-error regression

- [x] Record the user-reported `go test ./... -json -timeout=300s` result: exit 1 after the five-minute package timeout, with `TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError` as the only reported active test.
- [x] Trace the supplied stack to `lease.Release()` -> `removeRecoveryEntryAtRoot` -> deferred `dir.Close()` -> Windows `CloseHandle` at `host_argument_transaction_recovery_lease_marker_root_windows.go:77`. The publisher callback and its injected error assertions occur before the deferred Release, so the evidence localizes the stall to cleanup after publication-error propagation, not to the publisher callback.
- [x] Inspect the Windows removal implementation: it opens a read-only child handle, verifies exact bytes and identity, reopens the same entry with DELETE access, marks that handle for deletion, closes the child handle, then returns through the directory-handle close defer. The stack alone does not establish whether the kernel close is blocked by pending deletion, a filesystem/filter driver, or another Windows handle interaction.
- [ ] Re-run `go test . -run '^TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError$' -count=1 -v -timeout=45s` on Go 1.26.5 Windows with an outer command timeout above 60 seconds, preserving the complete stack if it reproduces.
- [ ] Run the successful Windows root-relative marker removal regression `TestRecoveryLeaseMarkerRootReadAndRemove` independently. Do not use `TestRecoveryLeaseMarkerRootRemovalRejectsReplacedContents` as the unlink-path probe: it rejects changed bytes before reaching the delete operation and therefore cannot exercise the hanging successful-removal path. Then run the Release regression independently to distinguish low-level removal from lease lifecycle.
- [ ] Add narrowly scoped phase diagnostics or an injectable close boundary only after the isolated run confirms the exact blocking phase; do not weaken pinned-root deletion, skip closing handles, or change publisher error propagation as a speculative workaround.
- Validation: user-reported full-suite run failed by timeout; no local checkout or Windows runtime is available in the assistant execution container. No test pass is inferred. CI/Actions remain excluded.


### 2026-12-28 — Correct the Windows marker-removal isolation probe

- [x] Inspect the existing positive-path regression `TestRecoveryLeaseMarkerRootReadAndRemove`: it writes a marker, reads it, calls `removeRecoveryEntryAtRoot` with matching bytes, and verifies the entry is absent. This is the correct isolated probe for the successful unlink path.
- [x] Correct the prior diagnostic recommendation: `TestRecoveryLeaseMarkerRootRemovalRejectsReplacedContents` intentionally supplies mismatching expected bytes and returns before opening the DELETE handle or calling `NtSetInformationFile`; it cannot reproduce a hang at the directory-handle close after successful deletion.
- [ ] Run `go test . -run '^TestRecoveryLeaseMarkerRootReadAndRemove$' -count=1 -v -timeout=45s` on Go 1.26.5 Windows. If it times out at the same directory CloseHandle, the problem is in the low-level successful removal path and not specific to Lease.Release.
- [ ] If the positive low-level removal test passes, run `go test . -run '^TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError$' -count=1 -v -timeout=45s` and compare the Release path. Keep the outer shell/reply timeout above 60 seconds so the Go timeout stack is preserved.
- Validation: source/test inspection only; no local checkout or Windows runtime is available here. No tests executed. CI/Actions remain excluded.


### 2026-12-28 — Confirm the Go 1.26.5 Windows close boundary

- [x] Inspect the Go 1.26.5 Windows runtime source used by the reported toolchain. `internal/poll.(*FD).Close` decrements the descriptor reference and waits for destruction; `FD.destroy` unregisters the poller and calls `syscall.CloseHandle` for ordinary file handles. This is consistent with the supplied stack and confirms the observed block is inside the native handle-close call, not in the lease mutex, marker read, or Go file I/O path.
- [x] Re-check `removeRecoveryEntryAtRoot`: the read handle is explicitly closed before the delete-capable handle is opened; the delete-capable child handle is explicitly closed after the synchronous `NtSetInformationFile(FileDispositionInformation)` call; only then does the deferred parent directory handle close run. The source uses a synchronous child handle and validates the NTSTATUS/IO_STATUS_BLOCK, but source inspection cannot establish why the filesystem blocks while closing the parent handle.
- [ ] Use the positive-path test `TestRecoveryLeaseMarkerRootReadAndRemove` as the first Windows isolation run, then compare with `TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError`. If the positive-path test reproduces, add phase-level test instrumentation around directory open, child open/read/close, disposition call, delete-handle close, and parent close before changing production behavior.
- Validation: Go 1.26.5 runtime source and repository source inspected remotely; no project tests executed because this environment has no checkout or Windows runtime. No production change is justified yet. CI/Actions remain excluded.


### 2026-12-28 — Review Go os.File wrapping of native Windows directory handles

- [x] Trace the directory-handle construction in `openHostArgumentTransactionStoreDirectoryPlatform`: `CreateFile` returns a synchronous directory handle, `os.NewFile` wraps it, metadata and reparse-point checks run, and callers later pass `dir.Fd()` as `OBJECT_ATTRIBUTES.RootDirectory` to synchronous `NtCreateFile` calls.
- [x] Compare with Go 1.26.5 Windows `os.File.Fd` and `internal/poll.FD.Close/destroy`: `Fd` disassociates the handle from IOCP before exposing it; Close waits for FD destruction, which ultimately invokes `CloseHandle`. No project-owned asynchronous operation or outstanding read on the parent directory handle is apparent in the inspected removal path.
- [x] This reduces (but does not eliminate) the likelihood that an outstanding Go file-I/O operation is keeping the parent directory descriptor alive. It does not explain a native `CloseHandle` stall, and it is not sufficient evidence to change the handle wrapper or bypass `os.File.Close`.
- [ ] On the affected Windows host, run `TestRecoveryLeaseMarkerRootReadAndRemove` first. If it reproduces, instrument only the test path with phase logs immediately before/after directory open, child read close, DELETE-handle open, `NtSetInformationFile`, DELETE-handle close, and parent close. Capture whether the native call returns and whether the child entry is absent before the parent close.
- Validation: remote source review only; no Go tests executed. No production changes. CI/Actions excluded.


### 2026-12-28 — Corrected Windows os.File runtime interpretation

- [x] Inspect Go 1.26.5 `internal/syscall/windows.IsNonblock`: it queries `FileModeInformation` with `NtQueryInformationFile` and classifies handles carrying synchronous-I/O mode bits as blocking.
- [x] The project's directory `CreateFile` flags do not include `FILE_FLAG_OVERLAPPED`, and the native child opens explicitly request `FILE_SYNCHRONOUS_IO_NONALERT`. Therefore `os.NewFile` wraps these as blocking handles; subsequent `dir.Fd()` does not disassociate an IOCP association because the descriptor is not pollable/overlapped. Correct the earlier shorthand that implied this path necessarily disassociates IOCP.
- [x] Go's `os.NewFile` does perform the `IsNonblock` query during wrapping, but that occurs immediately after handle creation, before this path issues child operations. The supplied hang stack is later in `CloseHandle`; there is no evidence that the initial mode query is the reported blocking point.
- [ ] Keep the next experiment unchanged: run the positive-path `TestRecoveryLeaseMarkerRootReadAndRemove` on the affected Windows host; if it reproduces, collect phase logs around the native operations before making a production change.
- Validation: Go 1.26.5 source inspection and repository source inspection only; no project tests executed. No production changes. CI/Actions excluded.


### 2026-12-28 — Cross-path check of Windows pinned-directory close

- [x] Confirm the pinned root is opened by `CreateFile` with read-attributes, synchronize, list-directory, and add-file access, shared read/write/delete, and backup-semantics plus open-reparse-point flags. It is then checked for directory type, captured identity, and non-reparse status.
- [x] Compare the marker removal path with independent Windows code paths: `cleanupRecoveryTempsAtRootWithEnumerationHook`, `cleanupHostArgumentTransactionStoreOrphanTemps`, marker reads, marker publication, and directory sync all open the same pinned-root abstraction and close the resulting `os.File` handle. The temp cleanup and staging cleanup paths also perform child unlink operations before closing the root handle.
- [x] This indicates the observed parent-directory `CloseHandle` stall may be a shared pinned-directory-handle lifecycle issue rather than unique to marker removal. It is not proof: these paths may differ in filesystem state, access pattern, or whether the directory contains pending-delete entries.
- [x] The shared close path means a useful discriminating experiment should compare: (1) open/validate/close an otherwise idle pinned directory; (2) open/read/close a child then close the directory; (3) open DELETE child, mark delete, close child, then close directory. Keep each case in an isolated temporary directory and log before/after each close. This can be implemented as Windows-only tests using the existing helpers, without weakening production behavior.
- [ ] Do not change production handle flags or replace `os.File.Close` until the above cases run on the affected Windows filesystem. In particular, do not remove the parent close or ignore close errors.
- Validation: source inspection only; no Go tests executed. CI/Actions excluded.


### 2026-12-28 — Add isolated Windows pinned-directory close probes

- [x] Added Windows-only `TestWindowsPinnedDirectoryCloseStages` in the existing Windows platform test file, with three independent subtests: idle directory open/close; child open/read/close followed by parent close; and DELETE child open/disposition/close followed by parent close.
- [x] Each operation emits a `t.Log` stage marker. Run with `-v` and a bounded Go timeout to identify the last completed native-handle boundary if the affected host stalls.
- [x] The delete case verifies the child pathname is absent after the DELETE handle closes and before the parent directory close, separating namespace completion from the final parent-handle close.
- [ ] Execute on the affected Windows host before changing production handle behavior. Suggested command: `go test . -run '^TestWindowsPinnedDirectoryCloseStages$' -count=1 -v -timeout=60s`; keep the outer command timeout above 75 seconds so the Go timeout stack is retained.
- Validation: source edit only; no Windows runtime available in this environment. No Go tests claimed. CI/Actions excluded.


### 2026-12-28 — Avoid redundant Windows receipt-directory handle close after no-op sync

- [x] Triage the new Windows timeout in `TestMutationBatchReconcilesInOrderAndPersistsEachReceipt`: the stack reaches `FileHostArgumentTransactionMutationReceiptStore.Save -> syncRoot -> syncHostArgumentTransactionStoreDirectory -> dir.Close -> CloseHandle`.
- [x] Confirm Windows reports receipt directory-entry sync as unsupported and `syncWALSnapshotDirectory` is a no-op on `!unix`. The previous receipt `syncRoot` path nevertheless opened a verified directory handle solely to run that no-op and immediately close the handle.
- [x] Change the default receipt `syncRoot` path to skip this redundant open/close when `DirectorySyncSupported()` is false. The Save call sites reach this boundary only after journal reading/validation or publication through the verified pinned-directory path. Explicit injected `syncDirectory` callbacks retain their existing root-validation and error-propagation behavior; platforms with real directory sync retain the platform implementation.
- [x] Existing tests already cover observable injected sync failures, retry after ambiguous publication, directory-sync capability reporting, removed roots, and replacement directories. These paths were reviewed as regression coverage; they were not executed in this environment.
- [ ] Run the focused Windows regression first: `go test . -run '^(TestMutationBatchReconcilesInOrderAndPersistsEachReceipt|TestFileMutationReceiptStoreDirectorySyncCapabilityMatchesPlatformImplementation|TestFileMutationReceiptStoreReportsRemovedDirectory|TestFileMutationReceiptStoreRejectsBackingPathReplacedByFile|TestFileMutationReceiptStoreRejectsBackingDirectoryReplacedByDirectory)$' -count=1 -v -timeout=90s`. Then run the previously added `TestWindowsPinnedDirectoryCloseStages` separately to continue diagnosing the broader CloseHandle issue.
- Validation: remote source change and test-coverage review only. No Go tests executed; Windows runtime is unavailable in this environment. CI/Actions excluded.


### 2026-12-28 — Isolate Windows recovery-epoch child-handle close

- [x] Triage `TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion`: the new stack no longer points at receipt-directory sync. It stops in `readRecoveryEpochFileAtRecoveryRoot` at the deferred `file.Close()`, after the epoch file has been opened relative to the pinned recovery root, metadata-validated, and read.
- [x] Confirm the Windows epoch reader closes the child epoch file before the deferred parent directory handle. The reported stack identifies the child file's `CloseHandle`, not the receipt store's directory-sync path. The earlier receipt sync optimization therefore does not address this independent close boundary.
- [x] Extend `TestWindowsPinnedDirectoryCloseStages` with `read-recovery-epoch-through-pinned-root`, which writes a valid eight-byte epoch counter and invokes the exact production Windows reader. This complements the generic child-read/parent-close probe and isolates the epoch reader's complete open/validate/read/child-close/parent-close sequence.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root$' -count=1 -v -timeout=60s` on the affected Windows host. Compare with the existing `read-child-then-close-directory` subtest and capture the final stage.
- [ ] If the epoch-reader probe hangs, collect a second stack and filesystem/antivirus context before changing handle access flags or replacing `os.File.Close`. Do not skip closing the epoch handle: that would leak handles and weaken lifecycle guarantees.
- Validation: remote source inspection and Windows-only test addition; no Go tests executed here. CI/Actions excluded.
 -count=1 -v -timeout=60s` passed (exit 0). This confirms the corrected stale-owner atomic-host-boundary regression passes independently; it does not validate the full package or the other test that appeared in the earlier timeout stack.
- [ ] Run `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` independently under Go 1.26.5 Windows, then run it together with `TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary`. The second reported test previously appeared in the timeout stack with `(0s)` elapsed and was inside the Windows gate-open syscall when the package-wide 5-minute alarm fired. The report does not establish an isolated hang; use a dedicated timeout before diagnosing a gate deadlock.
- [ ] Re-run the full package suite with a test timeout comfortably above 5 minutes and an outer command timeout that also exceeds it. The user's command wrapper currently reports its own timeout at 5m15s, so a longer Go `-timeout` alone will not help unless the outer execution limit is raised too.
- [x] Review the Windows recovery-gate open path and the existing cancellation regressions. The production opener performs synchronous `NtCreateFile` before the caller's post-open context check; the cancellation-during-open test exercises a deliberately blocked injected opener, not a blocked native filesystem syscall. The reported stack identifies the syscall active at the package alarm, but because the test had just started (`0s`) it does not prove the native open itself hung. Do not alter gate semantics until the second test is run alone with a dedicated timeout and its own elapsed-time/stack evidence.
- Validation: test assertion change committed as `6670fe9`; no test execution occurred in the assistant environment.

## 2026-12-28 — Make Recovery Lease Marker publication platform-API aware

- [x] Audit the complete marker lifecycle after the read/remove hardening. Publication still used `publishRecoveryLeaseMarkerAtRootWithOps` with joined pathnames on every non-Linux/non-Windows Unix target, so the root could be replaced between validation and link creation.
- [x] Add a descriptor-relative Unix publisher for Darwin, DragonFly, FreeBSD, NetBSD, and OpenBSD. It opens and verifies the root directory, creates the private temp entry with `openat(O_CREAT|O_EXCL|O_NOFOLLOW)`, writes and syncs the inode, publishes with no-replace `Linkat`, unlinks the private name relative to the same directory descriptor, and syncs the directory when the platform reports support.
- [x] Narrow the `Linkat` implementation build constraint to the five targets that actually expose `unix.Linkat` in `golang.org/x/sys v0.28.0`.
- [x] Add an AIX/Solaris-specific publisher that retains the existing no-replace path-based fallback. Source inspection found `Openat` and `Unlinkat` declarations but no `Linkat` wrapper for AIX or Solaris in this dependency version; do not make unsupported API calls or claim equivalent root-path race protection on these two targets.
- [x] Add regression tests for successful publication, temp-name cleanup, existing final-name no-replace behavior, and rejection of a replaced root identity.
- [ ] Execute the marker publish/read/remove regressions, full Windows suite, and the seven-target Unix cross-build matrix under Go 1.26.5. The user's last reported command only confirmed `go version`; no project test result has been supplied for these commits.
- Security boundary: descriptor-relative publication is implemented only where `Linkat` is available. AIX/Solaris retain a documented pathname fallback. Descriptor-relative removal still has a final same-name replacement window before `unlinkat`. CI/Actions were not inspected.

## 2026-12-28 — Pin the Unix Recovery Lease Marker root during removals

- [x] Audit the removal path separately from the root-relative reader. The existing `removeRecoveryEntryAtRoot` lived in the generic `!linux && !windows` fallback and used joined pathnames plus `os.Remove`, so Unix root-path replacement could redirect the final unlink despite the newly pinned read path.
- [x] Narrow `host_argument_transaction_recovery_lease_marker_root_fallback.go` to non-Linux/non-Windows/non-listed-Unix targets.
- [x] Add `host_argument_transaction_recovery_lease_marker_remove_unix.go`. It opens and identity-checks the root directory, uses `openat` with `O_NOFOLLOW|O_NONBLOCK` to inspect the entry, verifies inode identity and exact bounded contents, revalidates the root pathname, reopens the entry relative to the pinned directory, and unlinks through `unlinkat`.
- [x] Add deterministic tests for a root replacement after the initial metadata check and a same-content entry replacement. The root replacement must not redirect deletion into the replacement directory; the same-content replacement must not be mistaken for the originally inspected inode.
- [x] Inspect `golang.org/x/sys v0.28.0` Unix syscall declarations: `Openat` and `Unlinkat` are declared for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris. This is source/API inspection only, not cross-compilation.
- [ ] Run the new removal regressions and the complete Unix reader/epoch/receipt test matrix with Go 1.26.5; run the full Windows suite and Unix cross-builds. No tests were executed by the assistant in this iteration.
- Security boundary: descriptor-relative `unlinkat` prevents root pathname replacement from redirecting the operation. A final same-name replacement can still race between the last identity check and `unlinkat`; this fallback therefore retains the trusted, owner-controlled recovery-directory assumption and does not claim an atomic inode-bound unlink. CI/Actions were not inspected.

## 2026-12-28 — Pin the Unix Recovery Lease Marker root during reads

- [x] Inspect the portable `readRecoveryLeaseMarkerAtRoot` path: it validated the root pathname and then reopened the marker by a joined pathname, leaving a root-directory replacement window between validation and entry open.
- [x] Remove the generic pathname-based root-read implementation from `host_argument_transaction_recovery_lease_marker_root_fallback.go` while retaining its portable removal fallback.
- [x] Add `host_argument_transaction_recovery_lease_marker_root_unix.go`: open the store directory, compare the opened directory identity to the expected root, then use `unix.Openat(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; reject non-regular files and retain the 64 KiB bound.
- [x] Preserve the pathname-based root-reader fallback for JS/WASI and other non-Linux/non-Windows/non-Unix targets in `host_argument_transaction_recovery_lease_marker_root_other.go`; the Unix split must not leave those build targets without an implementation.
- [x] Extend the existing Unix marker reader test file with root-relative regular-file, symlink, and FIFO cases; keep tests consolidated within the same module test file.
- [ ] Validate direct and root-relative marker tests on Go 1.26.5 for supported Unix targets and run the full Windows suite. No tests were executed by the assistant in this iteration.
- Verification boundary: implementation and regression tests are committed; compile/runtime success remains unverified. CI/Actions were not inspected.

## 2026-12-28 — Harden portable Unix Recovery Lease Marker reads

- [x] Record the user-reported toolchain: `go1.26.5 windows/amd64`. This confirms Go 1.26 is available on the user's Windows host; it does not establish that the full suite passed or that Unix cross-builds ran.
- [x] Inspect `host_argument_transaction_recovery_lease_marker_read_other.go`: its `Lstat` then `OpenFile` sequence lacked `O_NOFOLLOW` on Unix. A raced symlink could be followed; a raced FIFO was not covered by a portable Unix-specific regression.
- [x] Narrow the generic marker-reader build constraint so AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris select a dedicated Unix implementation while Windows retains the generic implementation.
- [x] Add `host_argument_transaction_recovery_lease_marker_read_unix.go`: preserve the invocation-scoped post-Lstat test hook and identity/size checks, but open with `unix.Open(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; inspect the opened descriptor and reject non-regular files before accepting up to 64 KiB.
- [x] Add `host_argument_transaction_recovery_lease_marker_read_unix_test.go` for exact/over-limit reads, symlink rejection, and FIFO nonblocking behavior.
- [ ] Run the Windows full suite under the user's Go 1.26.5 environment, then run Unix tests and the seven-target Unix cross-build matrix. No test command has been executed by the assistant in this iteration.
- Verification boundary: implementation and tests are committed; source inspection does not establish compilation or runtime success. CI/Actions were not inspected.

## 2026-12-28 — Fix duplicate portable receipt symlink test declaration

- [x] Record the user-reported `go test ./... -json -timeout=300s` compile failure: `TestPortableReceiptJournalReaderRejectsSymlink` was declared both in `host_argument_test.go` and `host_argument_transaction_mutation_receipt_read_other_test.go`; package compilation stopped before running tests (zero failing test cases).
- [x] Keep the existing cross-platform symlink regression in `host_argument_test.go` (it skips Linux, where the portable pathname reader is not used).
- [x] Remove only the duplicate declaration from `host_argument_transaction_mutation_receipt_read_other_test.go`; retain its regular-file and directory rejection coverage.
- [ ] Re-run `go test ./... -json -timeout=300s` under the project's Go 1.26 toolchain and inspect the full JSON output for subsequent compile/runtime failures. The fix is committed remotely, but no local Bash execution is available in this assistant container.
- Verification boundary: this resolves the specific duplicate symbol visible in the supplied compiler diagnostic by source inspection; it is not a test pass. CI/Actions were not inspected.

## 2026-12-28 — Harden portable Unix Recovery Epoch reads

- [x] Re-read the current portable epoch fallback and confirm it still performs pathname-based checks before a potentially blocking open; the fallback read cap is applied only after open succeeds.
- [x] Add `host_argument_transaction_mutation_batch_recovery_epoch_read_unix.go`: open the verified store directory, compare its descriptor identity with the expected root, then use `unix.Openat(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; reject non-regular descriptors before reading at most nine bytes.
- [x] Narrow `host_argument_transaction_mutation_batch_recovery_epoch_read_fallback.go` so the Unix implementation owns AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris targets while Linux and Windows keep their existing specialized implementations.
- [x] Add `host_argument_transaction_mutation_batch_recovery_epoch_read_unix_test.go` covering regular-file reads and the nine-byte bound, symlink rejection, and nonblocking FIFO rejection. The test uses the existing x/sys Unix dependency; no unrelated production abstraction was introduced.
- [ ] Run the new Unix epoch tests, receipt reader tests, epoch high-water/corruption tests, and Go 1.26 cross-builds on all affected targets. No Bash test command ran because this execution container has no checkout and only Go 1.23.2.
- Verification boundary: source edits were committed to `main`; implementation and tests have not been compiled or executed here. Do not report tests as passing. CI/Actions were not inspected.


## 2026-12-28 — Implement nonblocking Unix receipt journal open

- [x] Reconfirm `main` as the only branch used for this iteration. Existing non-main branches were left untouched.
- [x] Replace the Unix receipt-reader path's `Lstat` + blocking `os.Open` sequence with `unix.Open(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; inspect the opened descriptor and reject non-regular files before reading the bounded journal frame.
- [x] Scope the generic pathname reader to targets outside the Unix build-tag set, so Unix targets select the nonblocking implementation while Linux retains its existing specialized implementation.
- [x] Reuse the existing `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking` in `host_argument_transaction_mutation_receipt_read_other_unix_test.go`; no new test file was created.
- [ ] Run the FIFO regression, receipt frame/corruption tests, and cross-builds for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris using Go 1.26. The existing regression is present but has not been executed in this environment.
- [ ] Review whether the same portable fallback risk in Recovery Epoch warrants a corresponding capability split after receipt-reader validation.
- Verification boundary: source changes are committed; no Bash test, vet, or cross-build ran. Do not report the regression as passing. CI/Actions were not inspected.


## 2026-12-28 — Recheck remote main and strengthen stale-lease handoff evidence

- [x] Reconfirm the remote default branch is `main`; branch listing also shows an existing `test/gosub-three-level-loop-boundaries` branch. Leave it untouched; all ongoing work remains restricted to `main`. Latest reviewed code/test change remains `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`.
- [x] Inspect commit `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`: it strengthens `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` to require the precise `ErrHostArgumentTransactionMutationReceiptStaleEpoch` from the predecessor's `Release()`, and compares successor marker bytes before/after the stale release before validating the successor lease. This is test-only; no production behavior changed in that commit.
- [x] Re-read the updated integration test in `host_argument_test.go` and confirm its assertions cover durable receipt state/epoch, stale predecessor Save rejection, exact stale Release classification, byte-for-byte successor marker preservation, and successor lease validity.
- [ ] Execute `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` and adjacent lease lifecycle tests on Go 1.26 in the supported Bash environment. Source inspection is not a test pass.
- [ ] Keep the Go 1.26 environment gate open: this execution environment has Go 1.23.2, no repository checkout, and DNS resolution for `github.com` fails. A direct Bash `git ls-remote` attempt exited 128 with `Could not resolve host: github.com`; do not claim local Git status, tests, or commits.
- [ ] Resume with the active validation sequence above once a Go 1.26 checkout is available. Do not make production changes without a reproducible defect and runtime evidence.
- Verification boundary: no project test or vet command ran in this iteration. CI/Actions were not inspected.

---

## 2026-12-28 — Audit file-backed recovery lease release fencing

- [x] Recheck repository metadata: default branch is `main`; the remote branch listing contains `main` and an existing `test/gosub-three-level-loop-boundaries`. Do not create, switch to, modify, or delete the latter; this workflow remains on `main`.
- [x] Review `host_argument_transaction_mutation_batch_recovery_lease.go` acquisition and release paths. Acquisition checks for an existing marker before allocating a fencing epoch, allocates the epoch before marker publication, publishes with no-replace semantics, and syncs the directory before returning the lease.
- [x] Review `fileHostArgumentTransactionMutationBatchRecoveryLease.Release`: it serializes through the operation gate; distinguishes an unexpected missing marker from a same-call unlink awaiting directory-sync retry; validates a changed marker as a newer owner only when identity fields match and the successor epoch is greater; refuses to remove a changed marker; and marks the lease released only after directory sync succeeds.
- [x] Cross-check the existing takeover regression in `host_argument_test.go`: stale predecessor Release must return the stale-epoch sentinel, leave successor marker bytes unchanged, and leave the successor lease valid.
- [ ] Execute the takeover regression plus missing-marker, directory-sync retry, stale-cleanup audit, and concurrent Release lifecycle tests with Go 1.26. Static source review is not runtime verification.
- [ ] Environment gate remains open: this Bash environment has Go 1.23.2, no local checkout, and failed GitHub DNS resolution. No project test, vet, or build ran in this iteration.
- Review outcome: no reproducible production defect established; do not change lease implementation without runtime evidence. CI/Actions remain excluded.

---

## 2026-12-28 — Review fencing-epoch readers and platform implementations

- [x] Inspect the Linux epoch reader and writer in `host_argument_transaction_mutation_batch_recovery_epoch_read_linux.go` and `host_argument_transaction_mutation_batch_recovery_epoch_write_linux.go`. Directory-relative `openat` uses `O_NOFOLLOW|O_NONBLOCK`, verifies regular-file type before reading, and caps the counter read at nine bytes; publication stages and syncs the eight-byte counter before rename and directory sync.
- [x] Inspect Windows epoch reader: it opens relative to the verified store directory, rejects directory/reparse attributes and non-regular handles, and limits reads to nine bytes.
- [x] Identify an additional portable-fallback hardening target in `host_argument_transaction_mutation_batch_recovery_epoch_read_fallback.go` / `host_argument_transaction_mutation_batch_recovery_epoch_write_fallback.go`: the reader performs `Lstat` followed by blocking pathname `Open`, then `SameFile`; a hostile replacement with a FIFO between those calls can block before descriptor validation. The fallback does cap bytes after opening, but that does not prevent the open-time race.
- [ ] Add a deterministic, bounded regression for epoch-reader path replacement where supported, and evaluate a platform-safe nonblocking/no-follow fallback or explicitly document the residual race on platforms without such primitives. Do not claim the Lstat/Open check removes the race.
- [ ] Run epoch corruption, symlink, FIFO, and high-water persistence tests on native Go 1.26 targets, including the portable fallback target.
- Review outcome: Linux and Windows reader paths appear bounded and reject special files based on source inspection; portable fallback retains a check-to-open race. No production edit made because target-platform reproduction and validation are unavailable in this environment. CI/Actions remain excluded.

---

## 2026-12-28 — Tighten portable epoch-reader regression scope

- [x] Inspect the existing `TestRecoveryEpochReadUsesOpenedRootAndRejectsSymlink` and `TestRecoveryEpochReadRejectsReplacementRootIdentity` coverage in `host_argument_test.go`: they verify regular-file reads, symlink rejection, and replacement-root identity, but do not exercise FIFO/special-file substitution or the Lstat-to-open race.
- [x] Confirm the generic `readRecoveryEpochFile` implementation uses `os.Lstat`, then blocking `os.Open`, then descriptor `Stat`/`SameFile`, and only afterward performs a 9-byte bounded read. Therefore the size bound does not mitigate a FIFO blocking during `Open`.
- [x] Distinguish the platform paths: Linux and Windows route through their own descriptor-relative implementations; the `!linux && !windows` path delegates to the generic pathname reader. The concern is specifically the portable fallback and any other caller of the generic helper, not the Linux/Windows specialized reader.
- [ ] Add a fallback-target FIFO test that runs the reader in a subprocess with a hard timeout (avoid leaking a permanently blocked goroutine); include replacement-race coverage if a deterministic injection seam can be introduced without weakening production behavior.
- [ ] Decide per supported fallback OS whether a native nonblocking/no-follow implementation can be provided; otherwise document the residual race as a platform limitation rather than asserting that `Lstat`/`SameFile` closes it.
- Validation status: source inspection only; no Go 1.26 runtime tests or cross-builds executed in this environment. CI/Actions remain excluded.

---

## 2026-12-28 — Review portable WAL snapshot-open race coverage

- [x] Inspect the portable WAL fallback in `host_argument_transaction_registry_wal_fs_other.go`: `openHostArgumentTransactionWALSnapshotWithHook` performs `Lstat`, then blocking `os.Open`, then descriptor/path identity checks. As with the epoch fallback, the later `SameFile` checks cannot prevent a FIFO substituted between the first two operations from blocking in `Open`.
- [x] Inspect `host_argument_transaction_registry_wal_other_test.go`: deterministic regular-file replacement tests exist for WAL and snapshot opens, but no FIFO replacement test currently exercises the snapshot-open boundary.
- [x] Inspect `host_argument_transaction_registry_wal_unix_fallback_test.go`: it already covers FIFO replacement during snapshot-temp cleanup using `O_NONBLOCK`; that is a separate path and does not cover portable snapshot opening.
- [ ] Add a subprocess-bounded FIFO replacement regression for `openHostArgumentTransactionWALSnapshotWithHook` on a target using `host_argument_transaction_registry_wal_fs_other.go`; preserve the existing deterministic regular-file replacement test.
- [ ] Evaluate whether each remaining fallback target can use a platform-specific nonblocking/no-follow open primitive. Do not change the shared fallback to a platform-specific syscall without build-tag isolation and native target validation.
- Validation status: source/test inspection only; no Go 1.26 test or cross-build executed. CI/Actions remain excluded.

---

## 2026-12-28 — Refine fallback FIFO scope and existing test patterns

- [x] Recheck build constraints before generalizing the WAL snapshot finding: `host_argument_transaction_registry_wal_fs_other.go` is selected only when the target is not Linux, Windows, Darwin, FreeBSD, OpenBSD, NetBSD, DragonFly, AIX, or Solaris. Darwin/BSD/AIX/Solaris have dedicated descriptor-relative snapshot readers; the pathname fallback finding must not be attributed to those targets.
- [x] Confirm the recovery epoch reader fallback is broader (`!linux && !windows`) and therefore remains a separate, wider portability concern than the WAL snapshot fallback.
- [x] Inspect the existing Unix receipt-journal FIFO regression in `host_argument_transaction_mutation_receipt_read_other_unix_test.go`: it uses a bounded wait and opens a FIFO writer after timeout to release a potentially blocked reader before failing. This is a useful cleanup pattern, but it is not a subprocess hard-timeout test and does not exercise WAL/epoch snapshot paths.
- [x] Resolve the WAL `fs_other` target set using `go tool dist list` plus Go build-tag aliases: after Android→Linux, iOS→Darwin, and illumos→Solaris matching, the remaining targets are `js`, `plan9`, and `wasip1`. These do not provide a POSIX named-pipe test target; do not add an inapplicable FIFO regression to this fallback. Preserve deterministic regular-file replacement coverage instead.
- [ ] For the broader epoch fallback, split Unix-like targets from non-Unix targets if introducing `O_NONBLOCK|O_NOFOLLOW` via `x/sys/unix`; preserve a portable implementation for targets without those flags and state its limits.
- Validation status: build-tag and source inspection only; no Go 1.26 native test or cross-build executed. CI/Actions remain excluded.

---

## 2026-12-28 — Correct WAL fallback FIFO target assumptions

- [x] Use Bash `go tool dist list` and `go help buildconstraint` to resolve implicit GOOS aliases: Android also matches Linux, iOS also matches Darwin, and illumos also matches Solaris.
- [x] Derive the actual `host_argument_transaction_registry_wal_fs_other.go` target set from its build constraint: among the listed GOOS values, only `js`, `plan9`, and `wasip1` remain. The earlier suggestion to target illumos for this fallback was incorrect because illumos selects the Solaris implementation.
- [x] Correct the active queue: do not add a POSIX FIFO regression to the WAL `fs_other` target set. Keep its deterministic regular-file replacement coverage; prioritize FIFO tests for the broader epoch fallback only on Unix-like targets that can create named pipes.
- [ ] Split the epoch fallback by supported OS capability and add a FIFO-safe reader implementation for applicable Unix targets; retain an explicit conservative fallback for targets without the required open flags/APIs.
- Validation boundary: only Go toolchain metadata/build-tag resolution was run under local Go 1.23.2. No repository checkout, project test, cross-build, or production edit. Go 1.26 environment gate remains open; CI/Actions excluded.

---

## 2026-12-28 — Identify an existing Unix FIFO regression failure in receipt reading

- [x] Re-read `host_argument_transaction_mutation_receipt_read_other.go`: its `!linux` implementation performs `Lstat` followed by blocking `os.Open`, then validates descriptor identity. A FIFO substituted before/during the open can block before the later checks.
- [x] Re-read `host_argument_transaction_mutation_receipt_read_other_unix_test.go`: `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking` runs that reader against a FIFO and waits two seconds. On timeout it opens a writer to release the blocked reader, then calls `t.Fatal`. Thus the test is a failure detector, not evidence that the current reader passes; source inspection predicts a failure on FIFO-capable targets selecting the `!linux` reader.
- [x] Confirm the existing Unix test's target set (`aix || darwin || dragonfly || freebsd || netbsd || openbsd || solaris`) and that the repository already depends on `golang.org/x/sys/unix`. Existing Darwin/BSD/AIX/Solaris WAL implementations demonstrate descriptor-relative `openat` and nonblocking/no-follow flags on several of those targets, but do not by themselves prove every Unix target's exact API availability.
- [x] Reconfirm the Recovery Epoch fallback has the same Lstat-to-blocking-Open weakness, with broader `!linux && !windows` selection; its generic helper additionally caps the read at nine bytes only after open succeeds.
- [ ] Fix the Unix receipt reader with a platform-scoped nonblocking/no-follow open, validate regular-file type before reading, and retain the existing frame-size validation. Keep a separate conservative reader for targets without those primitives.
- [ ] Apply the same capability split to Recovery Epoch reader; use directory-relative open where supported and preserve the nine-byte bound.
- [ ] Run `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking`, receipt corruption/frame-boundary tests, and epoch symlink/FIFO/high-water tests natively on Go 1.26 for each affected target. Do not mark these tests passing from static inspection.
- Finding classification: deterministic source-level defect in the current Unix receipt reader/test contract; runtime test has not been executed in this environment. No production code changed in this review because no Go 1.26 checkout/native Unix runner is available. CI/Actions excluded.

---

## Latest source-review notes (2026-12-28)


### 2026-12-28 — Recheck Windows root-relative recovery-gate open and timeout coverage

- [x] Re-read `openWindowsRecoveryGateAtRoot`: it pins the verified root directory handle, uses relative `NtCreateFile` with `FILE_OPEN_REPARSE_POINT` and no delete sharing, then verifies the returned handle is a regular non-reparse disk file. Existing-entry handling is an exclusive `FILE_CREATE` followed by `FILE_OPEN` on the name-collision path; it does not block on the package-local semaphore while the OS lock is held.
- [x] Re-read `acquireHostArgumentTransactionMutationBatchRecoveryGateWithOpener`: local semaphore wait is context-selectable; the native open itself is synchronous and has no cancellation primitive in this wrapper; after open, cancellation is checked before attempting the nonblocking OS lock and again after lock/identity validation.
- [x] Confirm existing coverage includes root replacement rejection, regular gate creation, root-relative competing-process serialization, and injected opener/validation cancellation cleanup. The injected opener test does not establish cancellation of a blocked native `NtCreateFile` call.
- [x] Review conclusion: no deterministic source-level deadlock was established. The reported stack's `0s` elapsed time remains consistent with the suite-wide timeout firing as this test began. Do not add an async goroutine wrapper around the native open: without a cancellable kernel operation that could leak a blocked goroutine and file/root handles.
- [ ] Obtain isolated Go 1.26.5 Windows results for `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` and `TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary`; if the former still hangs, capture its own timeout stack and elapsed time before changing native gate behavior.
- Validation: GitHub source review only. No local checkout, Windows runtime, Go 1.26.5 execution, or cross-build was available in this session. CI/Actions remain excluded.


### 2026-12-28 — Verify ambiguous recovery-lease publication failure contract

- [x] Re-read `TestRecoveryLeaseAcquireUsesInjectedDirectorySyncBoundary` and the `Acquire` publication sequence. The existing contract intentionally returns no lease when the post-publication directory sync fails, while retaining the visible marker: the sync result is ambiguous, so the store must fail closed rather than silently roll back ownership state.
- [x] Confirm the regression test requires explicit, externally verified stale-owner cleanup before that marker can be reclaimed. This is deliberate crash-safety behavior, not an orphan that may be automatically deleted or a safe case for Acquire to return a lease alongside an error.
- [x] Confirm the epoch sync-failure regression separately consumes the uncertain epoch and ensures the next acquisition advances to the next value instead of reusing it.
- [ ] Keep native Go 1.26.5 execution of the lease publication, epoch high-water, and Windows takeover regressions as an open validation gate; source inspection does not establish runtime success.
- Validation: existing test and production source reviewed on GitHub; no code changed and no test executed in this session. CI/Actions remain excluded.


### 2026-12-28 — Bind lease release authorization to an intact stale-cleanup audit

- [x] Re-read the release path: when the active marker is absent, a lease object may complete release only after finding a verified stale-cleanup audit bound to the exact original marker digest and operation identity.
- [x] Add `TestRecoveryLeaseReleaseRejectsTamperedStaleCleanupAudit`: acquire a lease, perform explicitly verified stale cleanup, alter the persisted audit's marker digest, and assert that the old lease's `Release` fails with the stale-epoch error instead of accepting the altered evidence.
- [ ] Run this regression together with `TestVerifiedStaleLeaseCleanupWaitsForInFlightReceiptPublication`, `TestMutationBatchRecoveryLeaseReleaseRejectsUnexpectedMissingMarker`, and the two Windows takeover/fencing regressions on Go 1.26.5.
- Validation: test added by source update only; it has not been executed in this environment. No claim of test success. CI/Actions remain excluded.


### 2026-12-28 — Reject ambiguous stale-cleanup audit JSON

- [x] Re-read the cleanup-audit reader and compare its decoder with the lease-marker decoder. The marker decoder rejects duplicate keys, unknown fields, and trailing JSON, but cleanup audits used permissive `json.Unmarshal`, which silently accepts duplicate keys and unknown fields.
- [x] Add a dedicated strict cleanup-audit decoder. It rejects duplicate keys (including case-insensitive aliases accepted by encoding/json), non-object roots, trailing JSON, and unknown fields before returning audit evidence.
- [x] Route stale-cleanup audit verification through the strict decoder; malformed evidence now fails closed rather than being interpreted using encoding/json's last-key-wins behavior.
- [x] Add focused regressions for valid audit JSON, duplicate keys, case-insensitive duplicate aliases, unknown fields, and trailing JSON in the existing consolidated `host_argument_test.go`.
- [ ] Execute the focused decoder and stale-cleanup release regressions under Go 1.26.5, followed by the relevant lease tests and full package suite. This environment has no repository checkout and cannot run the required native Windows validation.
- Validation: source and test changes committed directly to `main`; no local Bash test was run. CI/Actions remain excluded.


### 2026-12-28 — Record Windows Recovery Lease Release timeout after publisher-error regression

- [x] Record the user-reported `go test ./... -json -timeout=300s` result: exit 1 after the five-minute package timeout, with `TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError` as the only reported active test.
- [x] Trace the supplied stack to `lease.Release()` -> `removeRecoveryEntryAtRoot` -> deferred `dir.Close()` -> Windows `CloseHandle` at `host_argument_transaction_recovery_lease_marker_root_windows.go:77`. The publisher callback and its injected error assertions occur before the deferred Release, so the evidence localizes the stall to cleanup after publication-error propagation, not to the publisher callback.
- [x] Inspect the Windows removal implementation: it opens a read-only child handle, verifies exact bytes and identity, reopens the same entry with DELETE access, marks that handle for deletion, closes the child handle, then returns through the directory-handle close defer. The stack alone does not establish whether the kernel close is blocked by pending deletion, a filesystem/filter driver, or another Windows handle interaction.
- [ ] Re-run `go test . -run '^TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError$' -count=1 -v -timeout=45s` on Go 1.26.5 Windows with an outer command timeout above 60 seconds, preserving the complete stack if it reproduces.
- [ ] Run the successful Windows root-relative marker removal regression `TestRecoveryLeaseMarkerRootReadAndRemove` independently. Do not use `TestRecoveryLeaseMarkerRootRemovalRejectsReplacedContents` as the unlink-path probe: it rejects changed bytes before reaching the delete operation and therefore cannot exercise the hanging successful-removal path. Then run the Release regression independently to distinguish low-level removal from lease lifecycle.
- [ ] Add narrowly scoped phase diagnostics or an injectable close boundary only after the isolated run confirms the exact blocking phase; do not weaken pinned-root deletion, skip closing handles, or change publisher error propagation as a speculative workaround.
- Validation: user-reported full-suite run failed by timeout; no local checkout or Windows runtime is available in the assistant execution container. No test pass is inferred. CI/Actions remain excluded.


### 2026-12-28 — Correct the Windows marker-removal isolation probe

- [x] Inspect the existing positive-path regression `TestRecoveryLeaseMarkerRootReadAndRemove`: it writes a marker, reads it, calls `removeRecoveryEntryAtRoot` with matching bytes, and verifies the entry is absent. This is the correct isolated probe for the successful unlink path.
- [x] Correct the prior diagnostic recommendation: `TestRecoveryLeaseMarkerRootRemovalRejectsReplacedContents` intentionally supplies mismatching expected bytes and returns before opening the DELETE handle or calling `NtSetInformationFile`; it cannot reproduce a hang at the directory-handle close after successful deletion.
- [ ] Run `go test . -run '^TestRecoveryLeaseMarkerRootReadAndRemove$' -count=1 -v -timeout=45s` on Go 1.26.5 Windows. If it times out at the same directory CloseHandle, the problem is in the low-level successful removal path and not specific to Lease.Release.
- [ ] If the positive low-level removal test passes, run `go test . -run '^TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError$' -count=1 -v -timeout=45s` and compare the Release path. Keep the outer shell/reply timeout above 60 seconds so the Go timeout stack is preserved.
- Validation: source/test inspection only; no local checkout or Windows runtime is available here. No tests executed. CI/Actions remain excluded.


### 2026-12-28 — Confirm the Go 1.26.5 Windows close boundary

- [x] Inspect the Go 1.26.5 Windows runtime source used by the reported toolchain. `internal/poll.(*FD).Close` decrements the descriptor reference and waits for destruction; `FD.destroy` unregisters the poller and calls `syscall.CloseHandle` for ordinary file handles. This is consistent with the supplied stack and confirms the observed block is inside the native handle-close call, not in the lease mutex, marker read, or Go file I/O path.
- [x] Re-check `removeRecoveryEntryAtRoot`: the read handle is explicitly closed before the delete-capable handle is opened; the delete-capable child handle is explicitly closed after the synchronous `NtSetInformationFile(FileDispositionInformation)` call; only then does the deferred parent directory handle close run. The source uses a synchronous child handle and validates the NTSTATUS/IO_STATUS_BLOCK, but source inspection cannot establish why the filesystem blocks while closing the parent handle.
- [ ] Use the positive-path test `TestRecoveryLeaseMarkerRootReadAndRemove` as the first Windows isolation run, then compare with `TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError`. If the positive-path test reproduces, add phase-level test instrumentation around directory open, child open/read/close, disposition call, delete-handle close, and parent close before changing production behavior.
- Validation: Go 1.26.5 runtime source and repository source inspected remotely; no project tests executed because this environment has no checkout or Windows runtime. No production change is justified yet. CI/Actions remain excluded.


### 2026-12-28 — Review Go os.File wrapping of native Windows directory handles

- [x] Trace the directory-handle construction in `openHostArgumentTransactionStoreDirectoryPlatform`: `CreateFile` returns a synchronous directory handle, `os.NewFile` wraps it, metadata and reparse-point checks run, and callers later pass `dir.Fd()` as `OBJECT_ATTRIBUTES.RootDirectory` to synchronous `NtCreateFile` calls.
- [x] Compare with Go 1.26.5 Windows `os.File.Fd` and `internal/poll.FD.Close/destroy`: `Fd` disassociates the handle from IOCP before exposing it; Close waits for FD destruction, which ultimately invokes `CloseHandle`. No project-owned asynchronous operation or outstanding read on the parent directory handle is apparent in the inspected removal path.
- [x] This reduces (but does not eliminate) the likelihood that an outstanding Go file-I/O operation is keeping the parent directory descriptor alive. It does not explain a native `CloseHandle` stall, and it is not sufficient evidence to change the handle wrapper or bypass `os.File.Close`.
- [ ] On the affected Windows host, run `TestRecoveryLeaseMarkerRootReadAndRemove` first. If it reproduces, instrument only the test path with phase logs immediately before/after directory open, child read close, DELETE-handle open, `NtSetInformationFile`, DELETE-handle close, and parent close. Capture whether the native call returns and whether the child entry is absent before the parent close.
- Validation: remote source review only; no Go tests executed. No production changes. CI/Actions excluded.


### 2026-12-28 — Corrected Windows os.File runtime interpretation

- [x] Inspect Go 1.26.5 `internal/syscall/windows.IsNonblock`: it queries `FileModeInformation` with `NtQueryInformationFile` and classifies handles carrying synchronous-I/O mode bits as blocking.
- [x] The project's directory `CreateFile` flags do not include `FILE_FLAG_OVERLAPPED`, and the native child opens explicitly request `FILE_SYNCHRONOUS_IO_NONALERT`. Therefore `os.NewFile` wraps these as blocking handles; subsequent `dir.Fd()` does not disassociate an IOCP association because the descriptor is not pollable/overlapped. Correct the earlier shorthand that implied this path necessarily disassociates IOCP.
- [x] Go's `os.NewFile` does perform the `IsNonblock` query during wrapping, but that occurs immediately after handle creation, before this path issues child operations. The supplied hang stack is later in `CloseHandle`; there is no evidence that the initial mode query is the reported blocking point.
- [ ] Keep the next experiment unchanged: run the positive-path `TestRecoveryLeaseMarkerRootReadAndRemove` on the affected Windows host; if it reproduces, collect phase logs around the native operations before making a production change.
- Validation: Go 1.26.5 source inspection and repository source inspection only; no project tests executed. No production changes. CI/Actions excluded.


### 2026-12-28 — Cross-path check of Windows pinned-directory close

- [x] Confirm the pinned root is opened by `CreateFile` with read-attributes, synchronize, list-directory, and add-file access, shared read/write/delete, and backup-semantics plus open-reparse-point flags. It is then checked for directory type, captured identity, and non-reparse status.
- [x] Compare the marker removal path with independent Windows code paths: `cleanupRecoveryTempsAtRootWithEnumerationHook`, `cleanupHostArgumentTransactionStoreOrphanTemps`, marker reads, marker publication, and directory sync all open the same pinned-root abstraction and close the resulting `os.File` handle. The temp cleanup and staging cleanup paths also perform child unlink operations before closing the root handle.
- [x] This indicates the observed parent-directory `CloseHandle` stall may be a shared pinned-directory-handle lifecycle issue rather than unique to marker removal. It is not proof: these paths may differ in filesystem state, access pattern, or whether the directory contains pending-delete entries.
- [x] The shared close path means a useful discriminating experiment should compare: (1) open/validate/close an otherwise idle pinned directory; (2) open/read/close a child then close the directory; (3) open DELETE child, mark delete, close child, then close directory. Keep each case in an isolated temporary directory and log before/after each close. This can be implemented as Windows-only tests using the existing helpers, without weakening production behavior.
- [ ] Do not change production handle flags or replace `os.File.Close` until the above cases run on the affected Windows filesystem. In particular, do not remove the parent close or ignore close errors.
- Validation: source inspection only; no Go tests executed. CI/Actions excluded.


### 2026-12-28 — Add isolated Windows pinned-directory close probes

- [x] Added Windows-only `TestWindowsPinnedDirectoryCloseStages` in the existing Windows platform test file, with three independent subtests: idle directory open/close; child open/read/close followed by parent close; and DELETE child open/disposition/close followed by parent close.
- [x] Each operation emits a `t.Log` stage marker. Run with `-v` and a bounded Go timeout to identify the last completed native-handle boundary if the affected host stalls.
- [x] The delete case verifies the child pathname is absent after the DELETE handle closes and before the parent directory close, separating namespace completion from the final parent-handle close.
- [ ] Execute on the affected Windows host before changing production handle behavior. Suggested command: `go test . -run '^TestWindowsPinnedDirectoryCloseStages$' -count=1 -v -timeout=60s`; keep the outer command timeout above 75 seconds so the Go timeout stack is retained.
- Validation: source edit only; no Windows runtime available in this environment. No Go tests claimed. CI/Actions excluded.


### 2026-12-28 — Avoid redundant Windows receipt-directory handle close after no-op sync

- [x] Triage the new Windows timeout in `TestMutationBatchReconcilesInOrderAndPersistsEachReceipt`: the stack reaches `FileHostArgumentTransactionMutationReceiptStore.Save -> syncRoot -> syncHostArgumentTransactionStoreDirectory -> dir.Close -> CloseHandle`.
- [x] Confirm Windows reports receipt directory-entry sync as unsupported and `syncWALSnapshotDirectory` is a no-op on `!unix`. The previous receipt `syncRoot` path nevertheless opened a verified directory handle solely to run that no-op and immediately close the handle.
- [x] Change the default receipt `syncRoot` path to skip this redundant open/close when `DirectorySyncSupported()` is false. The Save call sites reach this boundary only after journal reading/validation or publication through the verified pinned-directory path. Explicit injected `syncDirectory` callbacks retain their existing root-validation and error-propagation behavior; platforms with real directory sync retain the platform implementation.
- [x] Existing tests already cover observable injected sync failures, retry after ambiguous publication, directory-sync capability reporting, removed roots, and replacement directories. These paths were reviewed as regression coverage; they were not executed in this environment.
- [ ] Run the focused Windows regression first: `go test . -run '^(TestMutationBatchReconcilesInOrderAndPersistsEachReceipt|TestFileMutationReceiptStoreDirectorySyncCapabilityMatchesPlatformImplementation|TestFileMutationReceiptStoreReportsRemovedDirectory|TestFileMutationReceiptStoreRejectsBackingPathReplacedByFile|TestFileMutationReceiptStoreRejectsBackingDirectoryReplacedByDirectory)$' -count=1 -v -timeout=90s`. Then run the previously added `TestWindowsPinnedDirectoryCloseStages` separately to continue diagnosing the broader CloseHandle issue.
- Validation: remote source change and test-coverage review only. No Go tests executed; Windows runtime is unavailable in this environment. CI/Actions excluded.


### 2026-12-28 — Isolate Windows recovery-epoch child-handle close

- [x] Triage `TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion`: the new stack no longer points at receipt-directory sync. It stops in `readRecoveryEpochFileAtRecoveryRoot` at the deferred `file.Close()`, after the epoch file has been opened relative to the pinned recovery root, metadata-validated, and read.
- [x] Confirm the Windows epoch reader closes the child epoch file before the deferred parent directory handle. The reported stack identifies the child file's `CloseHandle`, not the receipt store's directory-sync path. The earlier receipt sync optimization therefore does not address this independent close boundary.
- [x] Extend `TestWindowsPinnedDirectoryCloseStages` with `read-recovery-epoch-through-pinned-root`, which writes a valid eight-byte epoch counter and invokes the exact production Windows reader. This complements the generic child-read/parent-close probe and isolates the epoch reader's complete open/validate/read/child-close/parent-close sequence.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root$' -count=1 -v -timeout=60s` on the affected Windows host. Compare with the existing `read-child-then-close-directory` subtest and capture the final stage.
- [ ] If the epoch-reader probe hangs, collect a second stack and filesystem/antivirus context before changing handle access flags or replacing `os.File.Close`. Do not skip closing the epoch handle: that would leak handles and weaken lifecycle guarantees.
- Validation: remote source inspection and Windows-only test addition; no Go tests executed here. CI/Actions excluded.


## 2026-12-28 — Record atomic host-boundary fencing regression pass

- [x] Record the user-reported Bash result under Go 1.26.5 Windows: `go test . -run '^TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary$' -count=1 -v -timeout=60s` passed with exit 0.
- [x] User-reported independent predecessor-lease test passed (exit 0): `go test . -run '^TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover$' -count=1 -v -timeout=60s`.

## 2026-12-28 — Record combined stale-owner fencing regressions pass

- [x] User-reported Go 1.26.5 Windows Bash result: `go test . -run '^(TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary|TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover)$' -count=1 -v -timeout=120s` passed (exit 0).
- [x] Both stale-owner regressions pass together in one package process, covering atomic Host-boundary fencing and predecessor lease rejection after takeover.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root$' -count=1 -v -timeout=60s` on the affected Windows host; capture the final `stage:` log.
- [ ] Re-run the full suite only after confirming local branch/worktree state and arranging an outer Bash timeout longer than the Go test timeout.
- Validation: user-reported local Bash test passed (exit 0); no test was run in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Propagate Windows Recovery Epoch close errors

- [x] Review the Windows Recovery Epoch reader against adjacent pinned-root readers and find that its two deferred `Close()` calls silently discarded errors.
- [x] Change the reader to use named return values and join child-file and parent-directory close failures into the returned error, preserving the child-before-parent close order and existing bounded read/identity checks.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root$' -count=1 -v -timeout=60s` on Go 1.26.5 Windows. This diagnostic is still needed to determine whether native `CloseHandle` blocks; propagating returned close errors does not fix or explain a blocking close.
- [ ] Run the focused Recovery Epoch reader, recovery lease reopen/retry, and Windows package regressions after the close-stage probe.
- Validation: source change committed; no Bash tests executed in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Propagate Unix epoch and receipt journal close errors

- [x] Review portable Unix Recovery Epoch and Receipt Journal readers after the Windows close-error hardening; both silently discarded file close failures, and the epoch reader also discarded pinned-root directory close failures.
- [x] Update the Unix Recovery Epoch reader to join file and directory close failures into its named return error while preserving descriptor-relative `openat`, `O_NOFOLLOW`, `O_NONBLOCK`, regular-file validation, and the nine-byte read bound.
- [x] Update the portable Unix Receipt Journal reader to join file close failures into its named return error while preserving `O_NOFOLLOW`, `O_NONBLOCK`, regular-file validation, and frame validation.
- [ ] Run Unix reader tests and cross-builds for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris with Go 1.26.5; no runtime or cross-build validation was available in the assistant environment.
- [ ] Run the Windows pinned-root close probe to determine whether the reported native `CloseHandle` block reproduces after the close-error propagation change.
- Validation: source changes committed; no Bash tests executed in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Complete close-error propagation across pinned Unix readers

- [x] Continue the Unix descriptor-reader audit: the transaction-store reader silently discarded both child-file and pinned-directory close failures; the Recovery Lease Marker root reader discarded its pinned-directory close failure; the descriptor-relative marker publisher discarded its pinned-directory close failure.
- [x] Join those close failures into named return errors with `errors.Join`, preserving existing read, validation, publication, and sync errors. The transaction-store reader retains child-before-parent close order.
- [ ] Run the portable Unix reader and recovery-marker regression suites and the seven-target Go 1.26.5 cross-build matrix; execution remains pending in the user's environment.
- Validation: source changes committed directly to `main`; no Bash tests or cross-builds executed in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Extend close-error handling to Linux readers and Unix marker removal

- [x] Audit Linux-specific Receipt Journal and Recovery Epoch readers; both still discarded child-file close errors despite the portable Unix equivalents being hardened.
- [x] Join Linux child-file close failures into returned errors while preserving `O_NOFOLLOW`, `O_NONBLOCK`, regular-file checks, frame validation, and the nine-byte epoch read bound.
- [x] Audit descriptor-relative Unix Recovery Lease Marker removal; it reported child descriptor errors but discarded the pinned root directory close failure. Join that failure into the removal result without changing unlink ordering or identity checks.
- [ ] Run Linux and portable Unix reader/marker regression tests under Go 1.26.5, then execute the AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris cross-build matrix.
- [ ] Run the Windows pinned-root Recovery Epoch close probe; this remains independent and unverified.
- Validation: three source changes committed directly to `main`; no local Bash tests or cross-builds executed in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Finish Linux Recovery Lease Marker reader/publisher close handling

- [x] Audit Linux-specific marker operations after the cross-platform reader changes. The pathname marker reader discarded its file close error; the pinned-root marker reader discarded both child-file and directory close errors; the publisher discarded directory close errors and deferred temp-file close failures on early exits.
- [x] Join close failures into named return errors for both Linux marker readers and the publisher. Track whether the temp file has already been explicitly closed so the deferred cleanup does not treat a second `Close` as a new failure; preserve the original explicit close error when it occurs.
- [x] Also harden the standalone Linux recovery-epoch counter reader to propagate its file close error.
- [ ] Run Linux marker/epoch/receipt regression tests and the full package suite under Go 1.26.5; no test execution occurred in the assistant environment.
- [ ] Run the Windows pinned-root epoch close probe and the seven supported Unix cross-builds; both remain pending.
- Validation: four Linux production files updated and verified on remote `main`; CI/Actions excluded.


## 2026-12-28 — Reassess Recovery Epoch close stall and Linux marker publisher cleanup

- [x] Reconfirm the active remote development ref is `main` at `23ac86a93715a984e2c3c1d2a646a1e82bc727db`; no other branch was selected or modified.
- [x] Inspect the Windows pinned-root Recovery Epoch reader after the reported full-suite timeout. Its child-file and parent-directory `Close()` failures are now joined into the returned error, but the calls remain synchronous; error propagation cannot resolve a `CloseHandle` that itself blocks. Keep the isolated `TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root` probe as a required diagnostic, and do not claim the timeout is fixed without its Windows Bash result.
- [x] Reinspect the Linux root-relative Recovery Lease Marker publisher: the temp file is synced and explicitly closed before no-replace `linkat`; deferred cleanup closes the temp file on early exits and joins close errors, then closes the pinned directory. Existing publication ordering and owner-preservation behavior remain unchanged.
- [x] Confirm the marker publisher's existing regression coverage remains consolidated in `host_argument_test.go`; no per-case test file was added.
- [ ] Obtain the isolated Windows Recovery Epoch close-stage result, then rerun the named reopen/retry regression and full Go 1.26.5 suite with an outer Bash timeout longer than the Go test timeout. The stale-owner pair passing does not cover this close-stage failure.
- [ ] Run the Linux/portable Unix reader and marker regressions plus the seven-target Unix cross-build matrix; source inspection is not a substitute for execution.
- Validation: remote source review only. No Bash test, cross-build, or local worktree inspection was available in this assistant environment; no test is marked passed from this review. CI/Actions remain intentionally excluded.


## 2026-12-28 — Reconcile reported receipt retry test with remote main

- [x] Recheck the latest remote `main` ref (`3210aa32a09572e945b0ad39fdb40dc41e3f126c`) before further edits; repository default branch and active branch remain `main`.
- [x] Inspect the complete remote `host_argument_test.go` and receipt-store implementation around directory-sync retry. Remote main contains `TestFileMutationReceiptStoreReopenResyncsPublishedReceiptAfterDirectorySyncFailure` and the idempotent `Save` path calls `syncRoot()` when the already-published receipt exactly matches.
- [x] The user-reported test name `TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion` is not present in the current remote main test source. Do not infer that the local failure has been fixed or that the test is obsolete: the earlier timed-out pull left the user's actual local branch/worktree status unverified, and the reported test may exist in local-only changes or a different checkout state.
- [ ] Before changing the receipt retry implementation or synchronizing code, obtain the user's current Bash `git status --short --branch`, `git rev-parse HEAD`, and the exact test source/result. Preserve any local modifications; do not reset, clean, or overwrite them.
- [ ] Once local/remote provenance is reconciled, inspect whether the reported recovery-lease-fenced retry path uses the same receipt store instance, a reopened store, or a different wrapper; verify the journal remains contiguous and exactly one version is published after sync retry.
- Validation: remote source inspection only. No Bash test was executed and no runtime result is inferred. CI/Actions remain excluded.


## 2026-12-28 — Correct receipt retry test inventory and narrow Windows close diagnosis

- [x] Correct the previous iteration's test-inventory statement: the current remote `main` does contain `TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion` in `host_argument_test.go` (around line 17603). The earlier claim that this test was absent was an inspection error; do not use that claim to explain the user's timeout.
- [x] Re-read the complete regression. It publishes Applying, injects a post-publication directory-sync failure for Applied, verifies the frame through a newly opened store, retries through the reopened store under the same live lease, and asserts the journal versions are exactly `[1 2]` plus a final successful reopen/load.
- [x] Re-read the Windows epoch reader and the Windows pinned-directory stage probe. The reader opens the pinned root, opens the child relative to it, reads at most nine bytes, then closes the child and parent via deferred `os.File.Close`; close errors are joined, but a synchronous close that does not return remains outside error handling.
- [x] The existing Windows probe separates idle directory close, child-read then child/parent close, production epoch-reader close path, and child-delete then parent close. Its logs can identify the last completed stage when run with `-v`.
- [ ] Obtain the exact Windows Bash output for `go test . -run '^TestWindowsPinnedDirectoryCloseStages$' -count=1 -v -timeout=60s`. Do not alter handle flags, close order, or replace the pinned-root reader speculatively before this stage evidence is available.
- [ ] Then rerun `go test . -run '^TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion$' -count=1 -v -timeout=120s`, followed by the full package suite with an outer Bash timeout longer than the Go timeout.
- Validation: remote source inspection only; no Bash tests or cross-builds executed. CI/Actions remain excluded.


## 2026-12-28 — Add stage-level callbacks to the Windows Recovery Epoch close probe

- [x] Keep the public/internal production entry point `readRecoveryEpochFileAtRecoveryRoot` behavior unchanged: it delegates to a private helper with both close callbacks bound to `os.File.Close`.
- [x] Extract the existing reader body into `readRecoveryEpochFileAtRecoveryRootWithClose`. It rejects missing close callbacks, preserves pinned-directory and relative-child opens, preserves the 9-byte read limit, joins close errors, and retains LIFO close order (child file first, parent directory second).
- [x] Upgrade the Windows `read-recovery-epoch-through-pinned-root` probe to log immediately before and after each real production close callback. The final log now distinguishes a child-handle close stall from a parent-directory close stall.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages$' -count=1 -v -timeout=60s` on the affected Windows Git Bash host and capture the last stage log.
- [ ] Run the focused receipt retry regression and then the full Go test suite after the Windows probe result is known.
- Validation: inspected the exact GitHub commit diffs and verified only the intended reader and Windows test files changed in these two code commits. No local Bash execution or Windows runtime validation is available in this session; do not mark the new probe as passed. CI/Actions remain excluded.


## 2026-12-28 — Verify Windows Recovery Epoch close-error aggregation

- [x] Add `TestWindowsRecoveryEpochReaderCloseErrors` alongside the existing Windows platform tests. It exercises the extracted reader with real file/directory handles and injected close errors, asserts both errors remain discoverable through `errors.Is`, and verifies strict child-before-parent close order.
- [x] Verify that the helper rejects a missing close callback before opening handles.
- [x] Correct import ordering and keep the stage-probe documentation attached to `TestWindowsPinnedDirectoryCloseStages` rather than the new test.
- [ ] Run `go test . -run '^(TestWindowsRecoveryEpochReaderCloseErrors|TestWindowsPinnedDirectoryCloseStages)$' -count=1 -v -timeout=90s` on Windows Git Bash. Then rerun the focused receipt retry regression and full package suite.
- Validation: reviewed the GitHub diffs for the test addition and tidy-up; no local Bash, gofmt, Windows runtime, or cross-build execution was available. Do not treat source inspection as a passing test. CI/Actions remain excluded.


## 2026-12-28 — Complete symmetric close-callback validation and retry local checkout

- [x] Extend `TestWindowsRecoveryEpochReaderCloseErrors` to reject both missing close callbacks (file and directory), covering the symmetric guard paths.
- [x] Verify the new test-only commit changes only `host_argument_platform_windows_test.go`.
- [ ] Execute the Windows close-stage and close-error tests on the affected Windows Git Bash host; the result is still required before changing native handle flags or close behavior.
- [ ] Rerun the focused receipt retry test and full Go suite after Windows diagnosis.
- Validation attempt: the available Linux shell reports Go 1.23.2, but an isolated shallow clone failed because this execution environment cannot resolve `github.com`. No local repository checkout was created, no Go tests were run, and no local user worktree was touched. GitHub remote inspection confirms `main` at `dacbdafabdae93e6d570294111e59e574377218c`. CI/Actions remain excluded.


## 2026-12-28 — Cover Windows Recovery Epoch child-open failure cleanup

- [x] Extend `TestWindowsRecoveryEpochReaderCloseErrors` with a missing-child case. The Windows NTSTATUS translation maps object-name/path-not-found to `os.ErrNotExist`, so the test asserts the original open failure and injected parent-directory close failure are both preserved via `errors.Is`.
- [x] Assert the file close callback is not invoked when the child handle was never opened, while the parent directory close callback still runs exactly once.
- [x] Review `windowsTransactionStoreNTStatusError` and the relative `NtCreateFile` error path to ground the not-exist assertion in the implementation.
- [ ] Run `go test . -run '^TestWindowsRecoveryEpochReaderCloseErrors$' -count=1 -v -timeout=60s` on Windows, then the pinned-directory stage probe, receipt retry regression, and full suite.
- Validation: remote diff/source inspection only. No local test or gofmt execution is available in this session; this test remains unverified until run on Windows. CI/Actions remain excluded.

## 2026-12-28 — Resume iteration and reconcile remote main with available Bash environment

- [x] Recheck the remote branch search for the repository: the matching development branch is `main`; no branch was created, switched, or modified during this inspection.
- [x] Recheck recent commits. Remote `main` is at `30113a453c6169d5fc0954dd79fb3bf8e72bcbcd` (`docs: record Windows epoch open cleanup coverage`), following the Windows Recovery Epoch child-open cleanup regression commit `edc98e634790604f9a9af9b45d6c86c1dbaef166`.
- [x] Re-read the active task ledger and the latest implementation notes. P001 remains the highest-priority active task; P002/P003/P004 remain implemented but not runtime-accepted.
- [x] Reinspect the Unix Recovery Epoch reader and its consolidated test file. Confirmed pinned-root identity validation, descriptor-relative `Openat`, `O_NOFOLLOW|O_NONBLOCK`, regular-file validation, a nine-byte read cap, and FIFO/symlink/boundary regression cases. This is source review, not execution evidence.
- [x] Reinspect the Unix Recovery Lease Marker removal path. Confirmed descriptor-relative opens and `Unlinkat`, plus the documented final same-name replacement window between identity recheck and unlink.
- [x] Reinspect the Windows Recovery Epoch reader and its close-error helper. Confirmed child-before-parent close order, joined close errors, callback validation, and the missing-child cleanup regression in the latest commit.
- [ ] Obtain the user's actual local `git status --short --branch` and `git rev-parse HEAD` after the earlier timed-out pull. The available execution container is at `/`, has no checkout of this repository, and therefore cannot establish the user's local worktree state.
- [ ] Run project tests and cross-builds under Go 1.26. The available Bash environment reports `go1.23.2 linux/amd64`, while `go.mod` requires Go 1.26; do not run or report project tests as valid under this incompatible toolchain.
- [ ] Continue P001 by reconciling the user's Go 1.26.5 Windows Git Bash checkout and collecting the exact targeted test output for the Windows close-stage probe, close-error regression, receipt retry regression, and full suite. Then continue the independent Unix runtime/cross-build acceptance for P002/P003/P004.
- Validation: Bash environment inspection confirmed no repository checkout and Go 1.23.2. Remote GitHub source/commit inspection only; no project test, gofmt, or cross-build was executed. No production source change is claimed. CI/Actions were not inspected.


## 2026-12-28 — Reject non-regular Unix recovery markers before reading

- [x] Reinspect the Unix direct marker reader, pinned-root marker reader, and pinned-root removal path after reviewing their special-file protections.
- [x] Found a validation-order defect: each path opened with `O_NONBLOCK` but performed a bounded read before checking the opened descriptor's file type. Although this prevents the usual FIFO open hang, it can still issue a read against a non-regular device before rejecting it.
- [x] Reorder all three paths to stat and validate the opened descriptor as a regular file (and, where applicable, the expected inode) before reading any bytes.
- [x] Preserve explicit file-close error propagation on every early return, including descriptor-stat failure and non-regular/replaced entries; use `errors.Join` so a nil close error is not formatted as a spurious wrapped error.
- [x] Reuse the existing Unix marker tests for regular files, symlinks, FIFOs, size bounds, and removal identity checks; no test file was added.
- [ ] Run the direct marker reader, root-relative marker reader, removal, and publication regressions on Go 1.26.5 for the affected Unix targets; then run the Unix cross-build matrix and the Windows suite.
- Validation: source-only change review. No local checkout is available and the current Bash environment has Go 1.23.2, so no project tests, gofmt, or cross-build were executed. Do not mark P004 complete until runtime acceptance succeeds. CI/Actions were not inspected.


## 2026-12-28 — Reject Linux recovery FIFO before quarantine read

- [x] Reinspect the Linux-specific `removeRecoveryEntryAtRoot` implementation, distinct from the portable Unix implementation updated in the previous iteration.
- [x] Found the same validation-order issue in the Linux quarantine path: it called `io.ReadAll` immediately after `file.Stat`, and only afterward checked `Mode().IsRegular()`. The descriptor was opened with `O_NONBLOCK`, so FIFO open was nonblocking, but a read was still attempted before rejecting the special file.
- [x] Move the regular-file check directly after descriptor stat and before any content read. Reject non-regular entries without reading, while closing both the child file and pinned directory and preserving both close errors with `errors.Join`.
- [x] Keep the existing Linux stale-marker FIFO regression in `host_argument_platform_linux_test.go`; it already verifies that stale cleanup rejects and preserves a FIFO entry. No new test file was created.
- [ ] Run the Linux stale-marker FIFO, same-content replacement/quarantine, and marker reader regressions on Go 1.26.5, then the full suite and Unix cross-build matrix.
- Validation: source review and GitHub commit only. No local repository checkout is available in this Bash environment; Go 1.23.2 does not satisfy the repository's Go 1.26 requirement. No tests, gofmt, or cross-builds were executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve close failures in the portable receipt journal reader

- [x] Reinspect Linux, Unix, and fallback receipt journal readers alongside their existing tests.
- [x] Confirm Linux and supported Unix readers already use named return errors and join deferred file-close failures into the returned error.
- [x] Found that the portable fallback reader (build constraint !linux && !aix && !darwin && !dragonfly && !freebsd && !netbsd && !openbsd && !solaris) used a bare defer file.Close(), silently discarding close failures on successful reads and on earlier error returns.
- [x] Change the fallback reader to named return values and join a contextual close error using errors.Join, preserving the primary read/stat/identity error while making close failures observable.
- [x] Keep the existing portable regular-file and directory-rejection tests in the current test file; no test-file fragmentation.
- [ ] Run portable reader tests on Go 1.26.5 for Windows and at least one other fallback target, then run the receipt journal regression group and full suite.
- Validation: source inspection and remote commit only. No local project checkout is available in this Bash environment; installed Go is 1.23.2 while the module requires Go 1.26. No tests, gofmt, or cross-builds were executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve portable recovery epoch reader close failures

- [x] Extend the cross-platform close-error audit from receipt journals to the shared recovery epoch counter reader.
- [x] Found the non-Linux recovery epoch reader used a bare defer file.Close(), discarding close failures after a successful read and when an earlier validation/read error was returned.
- [x] Use named return values and errors.Join with a contextual close error, preserving the primary operation error.
- [x] Keep existing recovery epoch reader tests and platform-specific tests; no test-file fragmentation.
- [ ] Run recovery epoch reader regressions on Go 1.26.5 across Linux, Windows, and a supported Unix target; run relevant receipt/recovery tests and full suite.
- Validation: source inspection and remote commit only. No local project checkout is available in this Bash environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. No tests, gofmt, or cross-builds were executed. CI/Actions were not inspected.


## 2026-12-28 — Validate fallback recovery epoch entry names

- [x] Compare recovery epoch entry-name validation across Linux, Windows, supported Unix, and portable fallback readers.
- [x] Found the fallback reader joined the caller-supplied name to the root without applying the shared single-entry-name validator used by the other platform implementations. A traversal or absolute path could therefore escape the intended recovery root.
- [x] Apply validateHostArgumentTransactionStoreEntryName before root validation and pathname construction.
- [x] Add fallback-build-tagged regression coverage for empty, dot, dot-dot, parent traversal, absolute path, and valid regular-file reads.
- [ ] Run the fallback reader tests on Go 1.26.5 for an applicable fallback target, plus Linux/Windows/Unix recovery epoch suites and full tests.
- Validation: source inspection and remote commits only. No local project checkout is available in this Bash environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. Tests, gofmt, and cross-builds were not executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve fallback transaction-store reader close failures

- [x] Audit the compatibility transaction-store reader after the receipt journal and recovery epoch close-error fixes.
- [x] Found both the opened entry handle and pinned directory handle were closed with bare deferred Close calls, discarding close failures on success and on early error returns.
- [x] Convert the limited reader to named returns and join contextual file-close and directory-close errors; defer order preserves entry-before-directory close.
- [x] Add fallback-build-tagged tests for regular-file reads, invalid/escaping names, and directory rejection.
- [ ] Run fallback reader tests on a supported fallback target with Go 1.26.5; run reader regressions for Linux, Windows, Unix, and full suite.
- Validation: remote source review and commits only. No local checkout is available in this environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. No tests, gofmt, or cross-builds were executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve portable transaction-store directory close failures

- [x] Audit non-Linux/non-Windows transaction-store directory lifecycle across open, enumeration, portable publication, and directory-sync preparation.
- [x] Found identity-check error paths and the enumeration/publication/sync helpers discarded directory-handle Close failures.
- [x] Join close errors with the primary identity/stat/read errors; make publication and sync preparation abort if the validated directory handle cannot be closed cleanly.
- [x] Keep the documented pathname check-to-use limitation unchanged; this change improves error observability and does not claim to remove portable races.
- [ ] Run applicable Unix and fallback-target directory/store tests on Go 1.26.5, followed by the full suite.
- Validation: remote source review and commit only. No local project checkout is available in this environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. Tests, gofmt, and cross-builds were not executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve fallback recovery epoch temp cleanup failures

- [x] Audit portable Recovery Epoch publication and failure cleanup.
- [x] Found the fallback cleanup closure discarded temporary-file Close and Remove errors on chmod/write/sync failures; rename failure also discarded removal errors.
- [x] Track close/publication state and join contextual close/removal failures into the named return error without double-closing an already-closed handle.
- [x] Preserve the published epoch when directory sync fails, report the sync failure explicitly, and avoid treating a post-rename file as an unpublished temp.
- [x] Add fallback-build-tagged regression coverage injecting directory-sync failure and checking the published epoch bytes and absence of leftover temp files.
- [ ] Run applicable Unix and fallback-target Recovery Epoch writer/reader suites on Go 1.26.5, then the full suite.
- Validation: remote source review and commits only. No local project checkout is available in this environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. Tests, gofmt, and cross-builds were not executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve recovery gate acquisition close failures

- [x] Verify the Recovery Epoch increment call site: `Acquire` holds the per-operation cross-process recovery gate from before the current-owner check through epoch allocation and marker publication, so concurrent acquisitions for the same operation are serialized; the writer is not independently callable as a lease-store transaction.
- [x] Audit recovery-gate acquisition failure paths and found opened gate handles were closed with ignored errors after context cancellation, lock failure, and identity validation failure.
- [x] Join contextual gate-file close failures with the primary acquisition error on every post-open failure path, including cancellation while waiting for the OS lock.
- [x] Re-fetch and inspect the modified acquisition function; no ignored `_ = file.Close()` remains in that function.
- [ ] Run recovery lease/gate regression tests and the full suite on Go 1.26.5. Fault-injected close-error coverage remains desirable if a deterministic close seam can be added without broadening production API surface.
- Validation: remote source review and commits only. No local project checkout is available in this environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. Tests, gofmt, and cross-builds were not executed. CI/Actions were not inspected.
 -count=1 -v -timeout=60s` (exit 0). This independently confirms the corrected stale-owner `Release()` expectation; it does not satisfy the full-suite, local worktree, Unix runtime, or cross-build acceptance gates.
- [ ] Run the isolated production Recovery Epoch reader close probe: `go test . -run '^TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root$' -count=1 -v -timeout=60s`; preserve the final stage log.
- [x] Harden the Windows Recovery Epoch reader's close-error handling: both child-file and parent-directory `Close()` failures are now joined into the returned error, matching adjacent pinned-root readers; close order remains child before parent.
- [x] Harden the Unix Recovery Epoch reader and portable Unix Receipt Journal reader to join child-file close failures into their returned errors; the Unix Epoch reader also reports pinned-root directory close failures. Child-before-parent close ordering and bounded reads are preserved.
- [x] Extend close-error propagation to the Unix transaction-store reader (child file and pinned directory), Recovery Lease Marker root reader (pinned directory), and descriptor-relative marker publisher (pinned directory).

## Active task ledger

| ID | Priority | Module | Status | Progress |
|---|---|---|---|---:|
| P001 | P1 | Local toolchain / Git validation | 部分解除阻塞 | 40% |
| P002 | P1 | Receipt Journal readers | 进行中 | 80% |
| P003 | P1 | Recovery Epoch reader | 进行中 | 80% |
| P004 | P1 | Recovery Lease Marker publish/read/removal | 进行中 | 91% |

- **P001 — Restore a verifiable local Go 1.26 Bash environment.** Goal: inspect the post-timeout local branch/worktree without overwriting user changes and execute project validation. Acceptance: local branch is confirmed as `main`; worktree ownership is understood; Go 1.26.5 is available; relevant tests and builds report real Bash exit codes. Go 1.26.5 is confirmed on the user's Windows host, but the local branch/worktree and full-suite result remain unreported. The assistant execution container is not a repository checkout and has Go 1.23.2 only.
- **P002 — Harden Receipt Journal reads on Unix.** Goal: reject symlink/special-file substitution without blocking while retaining bounded frame validation. Acceptance: Linux and portable Unix regular-file, symlink, FIFO, frame-boundary and corruption tests pass; Unix cross-builds pass. Implementation and regression tests are present; runtime validation remains outstanding.
- **P003 — Harden Recovery Epoch reads on Unix.** Goal: open the epoch entry relative to a verified directory descriptor, reject final-component symlinks and special files without blocking, and retain the nine-byte corruption-detection bound. Acceptance: regular-file, symlink, FIFO, nine-byte-bound and epoch high-water tests pass on supported Unix targets; cross-builds pass. Implementation and targeted regression tests are present; runtime validation remains outstanding.
- **P004 — Harden Recovery Lease Marker publication, reads, and removal on Unix.** Audit JSON is now decoded fail-closed: duplicate keys (including case-folded aliases), unknown fields, and trailing JSON are rejected; dedicated parser regressions added. Runtime acceptance remains outstanding. Goal: reject symlink and special-file substitution without blocking, retain the 64 KiB size cap, use pinned-root operations where the target API supports them, and preserve no-replace publication semantics. Acceptance: direct/root-relative publish, read, and removal tests cover regular files, symlinks, FIFOs, size bounds, same-content entry replacement, root replacement, and existing-final-name collisions; full Windows suite and Unix cross-builds pass. Darwin, DragonFly, FreeBSD, NetBSD, and OpenBSD use descriptor-relative `Linkat` publication. AIX and Solaris do not expose `Linkat` in `x/sys/unix v0.28.0`, so their publication remains on the existing path-based no-replace fallback; this is an explicit platform security limitation, not equivalent root-replacement protection. Unix removal still has a final same-name race between identity recheck and `unlinkat`; runtime validation remains outstanding.

Progress snapshot: 4 active tasks; 0 completed, 4 in progress; mean task progress 72.5%; most recent implementation iteration 2026-12-28. Progress is implementation-stage only; no task is marked complete until runtime acceptance tests pass.

## 2026-12-28 — Reconcile stale lease Release assertion with fencing contract

- [x] Record user-reported `go test ./... -json -timeout=300s` result: exit 1 after the 5-minute package timeout. `TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary` expected `owner1.Release()` to succeed after epoch 2 had superseded epoch 1, but production correctly returned `ErrHostArgumentTransactionMutationReceiptStaleEpoch`.
- [x] Cross-check `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover`, which already requires the predecessor's `Release()` to return the same stale-epoch error while preserving the successor marker. Updated the earlier atomic-host-boundary test to assert the same contract; no production fencing behavior was weakened.
- [x] User-reported Windows Go 1.26.5 Bash result: `go test . -run '^TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary$' -count=1 -v -timeout=60s` passed (exit 0).
- [ ] Re-run the full package suite with a test timeout comfortably above 5 minutes and an outer command timeout that also exceeds it. The user's command wrapper previously reported its own timeout at 5m15s, so a longer Go `-timeout` alone will not help unless the outer execution limit is raised too.
- [x] Review the Windows recovery-gate open path and the existing cancellation regressions. The production opener performs synchronous `NtCreateFile` before the caller's post-open context check; the cancellation-during-open test exercises a deliberately blocked injected opener, not a blocked native filesystem syscall. The reported stack identifies the syscall active at the package alarm, but because the test had just started (`0s`) it does not prove the native open itself hung. Do not alter gate semantics until the second test is run alone with a dedicated timeout and its own elapsed-time/stack evidence.
- Validation: test assertion change committed as `6670fe9`; no test execution occurred in the assistant environment.

## 2026-12-28 — Make Recovery Lease Marker publication platform-API aware

- [x] Audit the complete marker lifecycle after the read/remove hardening. Publication still used `publishRecoveryLeaseMarkerAtRootWithOps` with joined pathnames on every non-Linux/non-Windows Unix target, so the root could be replaced between validation and link creation.
- [x] Add a descriptor-relative Unix publisher for Darwin, DragonFly, FreeBSD, NetBSD, and OpenBSD. It opens and verifies the root directory, creates the private temp entry with `openat(O_CREAT|O_EXCL|O_NOFOLLOW)`, writes and syncs the inode, publishes with no-replace `Linkat`, unlinks the private name relative to the same directory descriptor, and syncs the directory when the platform reports support.
- [x] Narrow the `Linkat` implementation build constraint to the five targets that actually expose `unix.Linkat` in `golang.org/x/sys v0.28.0`.
- [x] Add an AIX/Solaris-specific publisher that retains the existing no-replace path-based fallback. Source inspection found `Openat` and `Unlinkat` declarations but no `Linkat` wrapper for AIX or Solaris in this dependency version; do not make unsupported API calls or claim equivalent root-path race protection on these two targets.
- [x] Add regression tests for successful publication, temp-name cleanup, existing final-name no-replace behavior, and rejection of a replaced root identity.
- [ ] Execute the marker publish/read/remove regressions, full Windows suite, and the seven-target Unix cross-build matrix under Go 1.26.5. The user's last reported command only confirmed `go version`; no project test result has been supplied for these commits.
- Security boundary: descriptor-relative publication is implemented only where `Linkat` is available. AIX/Solaris retain a documented pathname fallback. Descriptor-relative removal still has a final same-name replacement window before `unlinkat`. CI/Actions were not inspected.

## 2026-12-28 — Pin the Unix Recovery Lease Marker root during removals

- [x] Audit the removal path separately from the root-relative reader. The existing `removeRecoveryEntryAtRoot` lived in the generic `!linux && !windows` fallback and used joined pathnames plus `os.Remove`, so Unix root-path replacement could redirect the final unlink despite the newly pinned read path.
- [x] Narrow `host_argument_transaction_recovery_lease_marker_root_fallback.go` to non-Linux/non-Windows/non-listed-Unix targets.
- [x] Add `host_argument_transaction_recovery_lease_marker_remove_unix.go`. It opens and identity-checks the root directory, uses `openat` with `O_NOFOLLOW|O_NONBLOCK` to inspect the entry, verifies inode identity and exact bounded contents, revalidates the root pathname, reopens the entry relative to the pinned directory, and unlinks through `unlinkat`.
- [x] Add deterministic tests for a root replacement after the initial metadata check and a same-content entry replacement. The root replacement must not redirect deletion into the replacement directory; the same-content replacement must not be mistaken for the originally inspected inode.
- [x] Inspect `golang.org/x/sys v0.28.0` Unix syscall declarations: `Openat` and `Unlinkat` are declared for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris. This is source/API inspection only, not cross-compilation.
- [ ] Run the new removal regressions and the complete Unix reader/epoch/receipt test matrix with Go 1.26.5; run the full Windows suite and Unix cross-builds. No tests were executed by the assistant in this iteration.
- Security boundary: descriptor-relative `unlinkat` prevents root pathname replacement from redirecting the operation. A final same-name replacement can still race between the last identity check and `unlinkat`; this fallback therefore retains the trusted, owner-controlled recovery-directory assumption and does not claim an atomic inode-bound unlink. CI/Actions were not inspected.

## 2026-12-28 — Pin the Unix Recovery Lease Marker root during reads

- [x] Inspect the portable `readRecoveryLeaseMarkerAtRoot` path: it validated the root pathname and then reopened the marker by a joined pathname, leaving a root-directory replacement window between validation and entry open.
- [x] Remove the generic pathname-based root-read implementation from `host_argument_transaction_recovery_lease_marker_root_fallback.go` while retaining its portable removal fallback.
- [x] Add `host_argument_transaction_recovery_lease_marker_root_unix.go`: open the store directory, compare the opened directory identity to the expected root, then use `unix.Openat(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; reject non-regular files and retain the 64 KiB bound.
- [x] Preserve the pathname-based root-reader fallback for JS/WASI and other non-Linux/non-Windows/non-Unix targets in `host_argument_transaction_recovery_lease_marker_root_other.go`; the Unix split must not leave those build targets without an implementation.
- [x] Extend the existing Unix marker reader test file with root-relative regular-file, symlink, and FIFO cases; keep tests consolidated within the same module test file.
- [ ] Validate direct and root-relative marker tests on Go 1.26.5 for supported Unix targets and run the full Windows suite. No tests were executed by the assistant in this iteration.
- Verification boundary: implementation and regression tests are committed; compile/runtime success remains unverified. CI/Actions were not inspected.

## 2026-12-28 — Harden portable Unix Recovery Lease Marker reads

- [x] Record the user-reported toolchain: `go1.26.5 windows/amd64`. This confirms Go 1.26 is available on the user's Windows host; it does not establish that the full suite passed or that Unix cross-builds ran.
- [x] Inspect `host_argument_transaction_recovery_lease_marker_read_other.go`: its `Lstat` then `OpenFile` sequence lacked `O_NOFOLLOW` on Unix. A raced symlink could be followed; a raced FIFO was not covered by a portable Unix-specific regression.
- [x] Narrow the generic marker-reader build constraint so AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris select a dedicated Unix implementation while Windows retains the generic implementation.
- [x] Add `host_argument_transaction_recovery_lease_marker_read_unix.go`: preserve the invocation-scoped post-Lstat test hook and identity/size checks, but open with `unix.Open(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; inspect the opened descriptor and reject non-regular files before accepting up to 64 KiB.
- [x] Add `host_argument_transaction_recovery_lease_marker_read_unix_test.go` for exact/over-limit reads, symlink rejection, and FIFO nonblocking behavior.
- [ ] Run the Windows full suite under the user's Go 1.26.5 environment, then run Unix tests and the seven-target Unix cross-build matrix. No test command has been executed by the assistant in this iteration.
- Verification boundary: implementation and tests are committed; source inspection does not establish compilation or runtime success. CI/Actions were not inspected.

## 2026-12-28 — Fix duplicate portable receipt symlink test declaration

- [x] Record the user-reported `go test ./... -json -timeout=300s` compile failure: `TestPortableReceiptJournalReaderRejectsSymlink` was declared both in `host_argument_test.go` and `host_argument_transaction_mutation_receipt_read_other_test.go`; package compilation stopped before running tests (zero failing test cases).
- [x] Keep the existing cross-platform symlink regression in `host_argument_test.go` (it skips Linux, where the portable pathname reader is not used).
- [x] Remove only the duplicate declaration from `host_argument_transaction_mutation_receipt_read_other_test.go`; retain its regular-file and directory rejection coverage.
- [ ] Re-run `go test ./... -json -timeout=300s` under the project's Go 1.26 toolchain and inspect the full JSON output for subsequent compile/runtime failures. The fix is committed remotely, but no local Bash execution is available in this assistant container.
- Verification boundary: this resolves the specific duplicate symbol visible in the supplied compiler diagnostic by source inspection; it is not a test pass. CI/Actions were not inspected.

## 2026-12-28 — Harden portable Unix Recovery Epoch reads

- [x] Re-read the current portable epoch fallback and confirm it still performs pathname-based checks before a potentially blocking open; the fallback read cap is applied only after open succeeds.
- [x] Add `host_argument_transaction_mutation_batch_recovery_epoch_read_unix.go`: open the verified store directory, compare its descriptor identity with the expected root, then use `unix.Openat(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; reject non-regular descriptors before reading at most nine bytes.
- [x] Narrow `host_argument_transaction_mutation_batch_recovery_epoch_read_fallback.go` so the Unix implementation owns AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris targets while Linux and Windows keep their existing specialized implementations.
- [x] Add `host_argument_transaction_mutation_batch_recovery_epoch_read_unix_test.go` covering regular-file reads and the nine-byte bound, symlink rejection, and nonblocking FIFO rejection. The test uses the existing x/sys Unix dependency; no unrelated production abstraction was introduced.
- [ ] Run the new Unix epoch tests, receipt reader tests, epoch high-water/corruption tests, and Go 1.26 cross-builds on all affected targets. No Bash test command ran because this execution container has no checkout and only Go 1.23.2.
- Verification boundary: source edits were committed to `main`; implementation and tests have not been compiled or executed here. Do not report tests as passing. CI/Actions were not inspected.


## 2026-12-28 — Implement nonblocking Unix receipt journal open

- [x] Reconfirm `main` as the only branch used for this iteration. Existing non-main branches were left untouched.
- [x] Replace the Unix receipt-reader path's `Lstat` + blocking `os.Open` sequence with `unix.Open(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; inspect the opened descriptor and reject non-regular files before reading the bounded journal frame.
- [x] Scope the generic pathname reader to targets outside the Unix build-tag set, so Unix targets select the nonblocking implementation while Linux retains its existing specialized implementation.
- [x] Reuse the existing `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking` in `host_argument_transaction_mutation_receipt_read_other_unix_test.go`; no new test file was created.
- [ ] Run the FIFO regression, receipt frame/corruption tests, and cross-builds for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris using Go 1.26. The existing regression is present but has not been executed in this environment.
- [ ] Review whether the same portable fallback risk in Recovery Epoch warrants a corresponding capability split after receipt-reader validation.
- Verification boundary: source changes are committed; no Bash test, vet, or cross-build ran. Do not report the regression as passing. CI/Actions were not inspected.


## 2026-12-28 — Recheck remote main and strengthen stale-lease handoff evidence

- [x] Reconfirm the remote default branch is `main`; branch listing also shows an existing `test/gosub-three-level-loop-boundaries` branch. Leave it untouched; all ongoing work remains restricted to `main`. Latest reviewed code/test change remains `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`.
- [x] Inspect commit `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`: it strengthens `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` to require the precise `ErrHostArgumentTransactionMutationReceiptStaleEpoch` from the predecessor's `Release()`, and compares successor marker bytes before/after the stale release before validating the successor lease. This is test-only; no production behavior changed in that commit.
- [x] Re-read the updated integration test in `host_argument_test.go` and confirm its assertions cover durable receipt state/epoch, stale predecessor Save rejection, exact stale Release classification, byte-for-byte successor marker preservation, and successor lease validity.
- [ ] Execute `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` and adjacent lease lifecycle tests on Go 1.26 in the supported Bash environment. Source inspection is not a test pass.
- [ ] Keep the Go 1.26 environment gate open: this execution environment has Go 1.23.2, no repository checkout, and DNS resolution for `github.com` fails. A direct Bash `git ls-remote` attempt exited 128 with `Could not resolve host: github.com`; do not claim local Git status, tests, or commits.
- [ ] Resume with the active validation sequence above once a Go 1.26 checkout is available. Do not make production changes without a reproducible defect and runtime evidence.
- Verification boundary: no project test or vet command ran in this iteration. CI/Actions were not inspected.

---

## 2026-12-28 — Audit file-backed recovery lease release fencing

- [x] Recheck repository metadata: default branch is `main`; the remote branch listing contains `main` and an existing `test/gosub-three-level-loop-boundaries`. Do not create, switch to, modify, or delete the latter; this workflow remains on `main`.
- [x] Review `host_argument_transaction_mutation_batch_recovery_lease.go` acquisition and release paths. Acquisition checks for an existing marker before allocating a fencing epoch, allocates the epoch before marker publication, publishes with no-replace semantics, and syncs the directory before returning the lease.
- [x] Review `fileHostArgumentTransactionMutationBatchRecoveryLease.Release`: it serializes through the operation gate; distinguishes an unexpected missing marker from a same-call unlink awaiting directory-sync retry; validates a changed marker as a newer owner only when identity fields match and the successor epoch is greater; refuses to remove a changed marker; and marks the lease released only after directory sync succeeds.
- [x] Cross-check the existing takeover regression in `host_argument_test.go`: stale predecessor Release must return the stale-epoch sentinel, leave successor marker bytes unchanged, and leave the successor lease valid.
- [ ] Execute the takeover regression plus missing-marker, directory-sync retry, stale-cleanup audit, and concurrent Release lifecycle tests with Go 1.26. Static source review is not runtime verification.
- [ ] Environment gate remains open: this Bash environment has Go 1.23.2, no local checkout, and failed GitHub DNS resolution. No project test, vet, or build ran in this iteration.
- Review outcome: no reproducible production defect established; do not change lease implementation without runtime evidence. CI/Actions remain excluded.

---

## 2026-12-28 — Review fencing-epoch readers and platform implementations

- [x] Inspect the Linux epoch reader and writer in `host_argument_transaction_mutation_batch_recovery_epoch_read_linux.go` and `host_argument_transaction_mutation_batch_recovery_epoch_write_linux.go`. Directory-relative `openat` uses `O_NOFOLLOW|O_NONBLOCK`, verifies regular-file type before reading, and caps the counter read at nine bytes; publication stages and syncs the eight-byte counter before rename and directory sync.
- [x] Inspect Windows epoch reader: it opens relative to the verified store directory, rejects directory/reparse attributes and non-regular handles, and limits reads to nine bytes.
- [x] Identify an additional portable-fallback hardening target in `host_argument_transaction_mutation_batch_recovery_epoch_read_fallback.go` / `host_argument_transaction_mutation_batch_recovery_epoch_write_fallback.go`: the reader performs `Lstat` followed by blocking pathname `Open`, then `SameFile`; a hostile replacement with a FIFO between those calls can block before descriptor validation. The fallback does cap bytes after opening, but that does not prevent the open-time race.
- [ ] Add a deterministic, bounded regression for epoch-reader path replacement where supported, and evaluate a platform-safe nonblocking/no-follow fallback or explicitly document the residual race on platforms without such primitives. Do not claim the Lstat/Open check removes the race.
- [ ] Run epoch corruption, symlink, FIFO, and high-water persistence tests on native Go 1.26 targets, including the portable fallback target.
- Review outcome: Linux and Windows reader paths appear bounded and reject special files based on source inspection; portable fallback retains a check-to-open race. No production edit made because target-platform reproduction and validation are unavailable in this environment. CI/Actions remain excluded.

---

## 2026-12-28 — Tighten portable epoch-reader regression scope

- [x] Inspect the existing `TestRecoveryEpochReadUsesOpenedRootAndRejectsSymlink` and `TestRecoveryEpochReadRejectsReplacementRootIdentity` coverage in `host_argument_test.go`: they verify regular-file reads, symlink rejection, and replacement-root identity, but do not exercise FIFO/special-file substitution or the Lstat-to-open race.
- [x] Confirm the generic `readRecoveryEpochFile` implementation uses `os.Lstat`, then blocking `os.Open`, then descriptor `Stat`/`SameFile`, and only afterward performs a 9-byte bounded read. Therefore the size bound does not mitigate a FIFO blocking during `Open`.
- [x] Distinguish the platform paths: Linux and Windows route through their own descriptor-relative implementations; the `!linux && !windows` path delegates to the generic pathname reader. The concern is specifically the portable fallback and any other caller of the generic helper, not the Linux/Windows specialized reader.
- [ ] Add a fallback-target FIFO test that runs the reader in a subprocess with a hard timeout (avoid leaking a permanently blocked goroutine); include replacement-race coverage if a deterministic injection seam can be introduced without weakening production behavior.
- [ ] Decide per supported fallback OS whether a native nonblocking/no-follow implementation can be provided; otherwise document the residual race as a platform limitation rather than asserting that `Lstat`/`SameFile` closes it.
- Validation status: source inspection only; no Go 1.26 runtime tests or cross-builds executed in this environment. CI/Actions remain excluded.

---

## 2026-12-28 — Review portable WAL snapshot-open race coverage

- [x] Inspect the portable WAL fallback in `host_argument_transaction_registry_wal_fs_other.go`: `openHostArgumentTransactionWALSnapshotWithHook` performs `Lstat`, then blocking `os.Open`, then descriptor/path identity checks. As with the epoch fallback, the later `SameFile` checks cannot prevent a FIFO substituted between the first two operations from blocking in `Open`.
- [x] Inspect `host_argument_transaction_registry_wal_other_test.go`: deterministic regular-file replacement tests exist for WAL and snapshot opens, but no FIFO replacement test currently exercises the snapshot-open boundary.
- [x] Inspect `host_argument_transaction_registry_wal_unix_fallback_test.go`: it already covers FIFO replacement during snapshot-temp cleanup using `O_NONBLOCK`; that is a separate path and does not cover portable snapshot opening.
- [ ] Add a subprocess-bounded FIFO replacement regression for `openHostArgumentTransactionWALSnapshotWithHook` on a target using `host_argument_transaction_registry_wal_fs_other.go`; preserve the existing deterministic regular-file replacement test.
- [ ] Evaluate whether each remaining fallback target can use a platform-specific nonblocking/no-follow open primitive. Do not change the shared fallback to a platform-specific syscall without build-tag isolation and native target validation.
- Validation status: source/test inspection only; no Go 1.26 test or cross-build executed. CI/Actions remain excluded.

---

## 2026-12-28 — Refine fallback FIFO scope and existing test patterns

- [x] Recheck build constraints before generalizing the WAL snapshot finding: `host_argument_transaction_registry_wal_fs_other.go` is selected only when the target is not Linux, Windows, Darwin, FreeBSD, OpenBSD, NetBSD, DragonFly, AIX, or Solaris. Darwin/BSD/AIX/Solaris have dedicated descriptor-relative snapshot readers; the pathname fallback finding must not be attributed to those targets.
- [x] Confirm the recovery epoch reader fallback is broader (`!linux && !windows`) and therefore remains a separate, wider portability concern than the WAL snapshot fallback.
- [x] Inspect the existing Unix receipt-journal FIFO regression in `host_argument_transaction_mutation_receipt_read_other_unix_test.go`: it uses a bounded wait and opens a FIFO writer after timeout to release a potentially blocked reader before failing. This is a useful cleanup pattern, but it is not a subprocess hard-timeout test and does not exercise WAL/epoch snapshot paths.
- [x] Resolve the WAL `fs_other` target set using `go tool dist list` plus Go build-tag aliases: after Android→Linux, iOS→Darwin, and illumos→Solaris matching, the remaining targets are `js`, `plan9`, and `wasip1`. These do not provide a POSIX named-pipe test target; do not add an inapplicable FIFO regression to this fallback. Preserve deterministic regular-file replacement coverage instead.
- [ ] For the broader epoch fallback, split Unix-like targets from non-Unix targets if introducing `O_NONBLOCK|O_NOFOLLOW` via `x/sys/unix`; preserve a portable implementation for targets without those flags and state its limits.
- Validation status: build-tag and source inspection only; no Go 1.26 native test or cross-build executed. CI/Actions remain excluded.

---

## 2026-12-28 — Correct WAL fallback FIFO target assumptions

- [x] Use Bash `go tool dist list` and `go help buildconstraint` to resolve implicit GOOS aliases: Android also matches Linux, iOS also matches Darwin, and illumos also matches Solaris.
- [x] Derive the actual `host_argument_transaction_registry_wal_fs_other.go` target set from its build constraint: among the listed GOOS values, only `js`, `plan9`, and `wasip1` remain. The earlier suggestion to target illumos for this fallback was incorrect because illumos selects the Solaris implementation.
- [x] Correct the active queue: do not add a POSIX FIFO regression to the WAL `fs_other` target set. Keep its deterministic regular-file replacement coverage; prioritize FIFO tests for the broader epoch fallback only on Unix-like targets that can create named pipes.
- [ ] Split the epoch fallback by supported OS capability and add a FIFO-safe reader implementation for applicable Unix targets; retain an explicit conservative fallback for targets without the required open flags/APIs.
- Validation boundary: only Go toolchain metadata/build-tag resolution was run under local Go 1.23.2. No repository checkout, project test, cross-build, or production edit. Go 1.26 environment gate remains open; CI/Actions excluded.

---

## 2026-12-28 — Identify an existing Unix FIFO regression failure in receipt reading

- [x] Re-read `host_argument_transaction_mutation_receipt_read_other.go`: its `!linux` implementation performs `Lstat` followed by blocking `os.Open`, then validates descriptor identity. A FIFO substituted before/during the open can block before the later checks.
- [x] Re-read `host_argument_transaction_mutation_receipt_read_other_unix_test.go`: `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking` runs that reader against a FIFO and waits two seconds. On timeout it opens a writer to release the blocked reader, then calls `t.Fatal`. Thus the test is a failure detector, not evidence that the current reader passes; source inspection predicts a failure on FIFO-capable targets selecting the `!linux` reader.
- [x] Confirm the existing Unix test's target set (`aix || darwin || dragonfly || freebsd || netbsd || openbsd || solaris`) and that the repository already depends on `golang.org/x/sys/unix`. Existing Darwin/BSD/AIX/Solaris WAL implementations demonstrate descriptor-relative `openat` and nonblocking/no-follow flags on several of those targets, but do not by themselves prove every Unix target's exact API availability.
- [x] Reconfirm the Recovery Epoch fallback has the same Lstat-to-blocking-Open weakness, with broader `!linux && !windows` selection; its generic helper additionally caps the read at nine bytes only after open succeeds.
- [ ] Fix the Unix receipt reader with a platform-scoped nonblocking/no-follow open, validate regular-file type before reading, and retain the existing frame-size validation. Keep a separate conservative reader for targets without those primitives.
- [ ] Apply the same capability split to Recovery Epoch reader; use directory-relative open where supported and preserve the nine-byte bound.
- [ ] Run `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking`, receipt corruption/frame-boundary tests, and epoch symlink/FIFO/high-water tests natively on Go 1.26 for each affected target. Do not mark these tests passing from static inspection.
- Finding classification: deterministic source-level defect in the current Unix receipt reader/test contract; runtime test has not been executed in this environment. No production code changed in this review because no Go 1.26 checkout/native Unix runner is available. CI/Actions excluded.

---

## Latest source-review notes (2026-12-28)


### 2026-12-28 — Recheck Windows root-relative recovery-gate open and timeout coverage

- [x] Re-read `openWindowsRecoveryGateAtRoot`: it pins the verified root directory handle, uses relative `NtCreateFile` with `FILE_OPEN_REPARSE_POINT` and no delete sharing, then verifies the returned handle is a regular non-reparse disk file. Existing-entry handling is an exclusive `FILE_CREATE` followed by `FILE_OPEN` on the name-collision path; it does not block on the package-local semaphore while the OS lock is held.
- [x] Re-read `acquireHostArgumentTransactionMutationBatchRecoveryGateWithOpener`: local semaphore wait is context-selectable; the native open itself is synchronous and has no cancellation primitive in this wrapper; after open, cancellation is checked before attempting the nonblocking OS lock and again after lock/identity validation.
- [x] Confirm existing coverage includes root replacement rejection, regular gate creation, root-relative competing-process serialization, and injected opener/validation cancellation cleanup. The injected opener test does not establish cancellation of a blocked native `NtCreateFile` call.
- [x] Review conclusion: no deterministic source-level deadlock was established. The reported stack's `0s` elapsed time remains consistent with the suite-wide timeout firing as this test began. Do not add an async goroutine wrapper around the native open: without a cancellable kernel operation that could leak a blocked goroutine and file/root handles.
- [ ] Obtain isolated Go 1.26.5 Windows results for `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` and `TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary`; if the former still hangs, capture its own timeout stack and elapsed time before changing native gate behavior.
- Validation: GitHub source review only. No local checkout, Windows runtime, Go 1.26.5 execution, or cross-build was available in this session. CI/Actions remain excluded.


### 2026-12-28 — Verify ambiguous recovery-lease publication failure contract

- [x] Re-read `TestRecoveryLeaseAcquireUsesInjectedDirectorySyncBoundary` and the `Acquire` publication sequence. The existing contract intentionally returns no lease when the post-publication directory sync fails, while retaining the visible marker: the sync result is ambiguous, so the store must fail closed rather than silently roll back ownership state.
- [x] Confirm the regression test requires explicit, externally verified stale-owner cleanup before that marker can be reclaimed. This is deliberate crash-safety behavior, not an orphan that may be automatically deleted or a safe case for Acquire to return a lease alongside an error.
- [x] Confirm the epoch sync-failure regression separately consumes the uncertain epoch and ensures the next acquisition advances to the next value instead of reusing it.
- [ ] Keep native Go 1.26.5 execution of the lease publication, epoch high-water, and Windows takeover regressions as an open validation gate; source inspection does not establish runtime success.
- Validation: existing test and production source reviewed on GitHub; no code changed and no test executed in this session. CI/Actions remain excluded.


### 2026-12-28 — Bind lease release authorization to an intact stale-cleanup audit

- [x] Re-read the release path: when the active marker is absent, a lease object may complete release only after finding a verified stale-cleanup audit bound to the exact original marker digest and operation identity.
- [x] Add `TestRecoveryLeaseReleaseRejectsTamperedStaleCleanupAudit`: acquire a lease, perform explicitly verified stale cleanup, alter the persisted audit's marker digest, and assert that the old lease's `Release` fails with the stale-epoch error instead of accepting the altered evidence.
- [ ] Run this regression together with `TestVerifiedStaleLeaseCleanupWaitsForInFlightReceiptPublication`, `TestMutationBatchRecoveryLeaseReleaseRejectsUnexpectedMissingMarker`, and the two Windows takeover/fencing regressions on Go 1.26.5.
- Validation: test added by source update only; it has not been executed in this environment. No claim of test success. CI/Actions remain excluded.


### 2026-12-28 — Reject ambiguous stale-cleanup audit JSON

- [x] Re-read the cleanup-audit reader and compare its decoder with the lease-marker decoder. The marker decoder rejects duplicate keys, unknown fields, and trailing JSON, but cleanup audits used permissive `json.Unmarshal`, which silently accepts duplicate keys and unknown fields.
- [x] Add a dedicated strict cleanup-audit decoder. It rejects duplicate keys (including case-insensitive aliases accepted by encoding/json), non-object roots, trailing JSON, and unknown fields before returning audit evidence.
- [x] Route stale-cleanup audit verification through the strict decoder; malformed evidence now fails closed rather than being interpreted using encoding/json's last-key-wins behavior.
- [x] Add focused regressions for valid audit JSON, duplicate keys, case-insensitive duplicate aliases, unknown fields, and trailing JSON in the existing consolidated `host_argument_test.go`.
- [ ] Execute the focused decoder and stale-cleanup release regressions under Go 1.26.5, followed by the relevant lease tests and full package suite. This environment has no repository checkout and cannot run the required native Windows validation.
- Validation: source and test changes committed directly to `main`; no local Bash test was run. CI/Actions remain excluded.


### 2026-12-28 — Record Windows Recovery Lease Release timeout after publisher-error regression

- [x] Record the user-reported `go test ./... -json -timeout=300s` result: exit 1 after the five-minute package timeout, with `TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError` as the only reported active test.
- [x] Trace the supplied stack to `lease.Release()` -> `removeRecoveryEntryAtRoot` -> deferred `dir.Close()` -> Windows `CloseHandle` at `host_argument_transaction_recovery_lease_marker_root_windows.go:77`. The publisher callback and its injected error assertions occur before the deferred Release, so the evidence localizes the stall to cleanup after publication-error propagation, not to the publisher callback.
- [x] Inspect the Windows removal implementation: it opens a read-only child handle, verifies exact bytes and identity, reopens the same entry with DELETE access, marks that handle for deletion, closes the child handle, then returns through the directory-handle close defer. The stack alone does not establish whether the kernel close is blocked by pending deletion, a filesystem/filter driver, or another Windows handle interaction.
- [ ] Re-run `go test . -run '^TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError$' -count=1 -v -timeout=45s` on Go 1.26.5 Windows with an outer command timeout above 60 seconds, preserving the complete stack if it reproduces.
- [ ] Run the successful Windows root-relative marker removal regression `TestRecoveryLeaseMarkerRootReadAndRemove` independently. Do not use `TestRecoveryLeaseMarkerRootRemovalRejectsReplacedContents` as the unlink-path probe: it rejects changed bytes before reaching the delete operation and therefore cannot exercise the hanging successful-removal path. Then run the Release regression independently to distinguish low-level removal from lease lifecycle.
- [ ] Add narrowly scoped phase diagnostics or an injectable close boundary only after the isolated run confirms the exact blocking phase; do not weaken pinned-root deletion, skip closing handles, or change publisher error propagation as a speculative workaround.
- Validation: user-reported full-suite run failed by timeout; no local checkout or Windows runtime is available in the assistant execution container. No test pass is inferred. CI/Actions remain excluded.


### 2026-12-28 — Correct the Windows marker-removal isolation probe

- [x] Inspect the existing positive-path regression `TestRecoveryLeaseMarkerRootReadAndRemove`: it writes a marker, reads it, calls `removeRecoveryEntryAtRoot` with matching bytes, and verifies the entry is absent. This is the correct isolated probe for the successful unlink path.
- [x] Correct the prior diagnostic recommendation: `TestRecoveryLeaseMarkerRootRemovalRejectsReplacedContents` intentionally supplies mismatching expected bytes and returns before opening the DELETE handle or calling `NtSetInformationFile`; it cannot reproduce a hang at the directory-handle close after successful deletion.
- [ ] Run `go test . -run '^TestRecoveryLeaseMarkerRootReadAndRemove$' -count=1 -v -timeout=45s` on Go 1.26.5 Windows. If it times out at the same directory CloseHandle, the problem is in the low-level successful removal path and not specific to Lease.Release.
- [ ] If the positive low-level removal test passes, run `go test . -run '^TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError$' -count=1 -v -timeout=45s` and compare the Release path. Keep the outer shell/reply timeout above 60 seconds so the Go timeout stack is preserved.
- Validation: source/test inspection only; no local checkout or Windows runtime is available here. No tests executed. CI/Actions remain excluded.


### 2026-12-28 — Confirm the Go 1.26.5 Windows close boundary

- [x] Inspect the Go 1.26.5 Windows runtime source used by the reported toolchain. `internal/poll.(*FD).Close` decrements the descriptor reference and waits for destruction; `FD.destroy` unregisters the poller and calls `syscall.CloseHandle` for ordinary file handles. This is consistent with the supplied stack and confirms the observed block is inside the native handle-close call, not in the lease mutex, marker read, or Go file I/O path.
- [x] Re-check `removeRecoveryEntryAtRoot`: the read handle is explicitly closed before the delete-capable handle is opened; the delete-capable child handle is explicitly closed after the synchronous `NtSetInformationFile(FileDispositionInformation)` call; only then does the deferred parent directory handle close run. The source uses a synchronous child handle and validates the NTSTATUS/IO_STATUS_BLOCK, but source inspection cannot establish why the filesystem blocks while closing the parent handle.
- [ ] Use the positive-path test `TestRecoveryLeaseMarkerRootReadAndRemove` as the first Windows isolation run, then compare with `TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError`. If the positive-path test reproduces, add phase-level test instrumentation around directory open, child open/read/close, disposition call, delete-handle close, and parent close before changing production behavior.
- Validation: Go 1.26.5 runtime source and repository source inspected remotely; no project tests executed because this environment has no checkout or Windows runtime. No production change is justified yet. CI/Actions remain excluded.


### 2026-12-28 — Review Go os.File wrapping of native Windows directory handles

- [x] Trace the directory-handle construction in `openHostArgumentTransactionStoreDirectoryPlatform`: `CreateFile` returns a synchronous directory handle, `os.NewFile` wraps it, metadata and reparse-point checks run, and callers later pass `dir.Fd()` as `OBJECT_ATTRIBUTES.RootDirectory` to synchronous `NtCreateFile` calls.
- [x] Compare with Go 1.26.5 Windows `os.File.Fd` and `internal/poll.FD.Close/destroy`: `Fd` disassociates the handle from IOCP before exposing it; Close waits for FD destruction, which ultimately invokes `CloseHandle`. No project-owned asynchronous operation or outstanding read on the parent directory handle is apparent in the inspected removal path.
- [x] This reduces (but does not eliminate) the likelihood that an outstanding Go file-I/O operation is keeping the parent directory descriptor alive. It does not explain a native `CloseHandle` stall, and it is not sufficient evidence to change the handle wrapper or bypass `os.File.Close`.
- [ ] On the affected Windows host, run `TestRecoveryLeaseMarkerRootReadAndRemove` first. If it reproduces, instrument only the test path with phase logs immediately before/after directory open, child read close, DELETE-handle open, `NtSetInformationFile`, DELETE-handle close, and parent close. Capture whether the native call returns and whether the child entry is absent before the parent close.
- Validation: remote source review only; no Go tests executed. No production changes. CI/Actions excluded.


### 2026-12-28 — Corrected Windows os.File runtime interpretation

- [x] Inspect Go 1.26.5 `internal/syscall/windows.IsNonblock`: it queries `FileModeInformation` with `NtQueryInformationFile` and classifies handles carrying synchronous-I/O mode bits as blocking.
- [x] The project's directory `CreateFile` flags do not include `FILE_FLAG_OVERLAPPED`, and the native child opens explicitly request `FILE_SYNCHRONOUS_IO_NONALERT`. Therefore `os.NewFile` wraps these as blocking handles; subsequent `dir.Fd()` does not disassociate an IOCP association because the descriptor is not pollable/overlapped. Correct the earlier shorthand that implied this path necessarily disassociates IOCP.
- [x] Go's `os.NewFile` does perform the `IsNonblock` query during wrapping, but that occurs immediately after handle creation, before this path issues child operations. The supplied hang stack is later in `CloseHandle`; there is no evidence that the initial mode query is the reported blocking point.
- [ ] Keep the next experiment unchanged: run the positive-path `TestRecoveryLeaseMarkerRootReadAndRemove` on the affected Windows host; if it reproduces, collect phase logs around the native operations before making a production change.
- Validation: Go 1.26.5 source inspection and repository source inspection only; no project tests executed. No production changes. CI/Actions excluded.


### 2026-12-28 — Cross-path check of Windows pinned-directory close

- [x] Confirm the pinned root is opened by `CreateFile` with read-attributes, synchronize, list-directory, and add-file access, shared read/write/delete, and backup-semantics plus open-reparse-point flags. It is then checked for directory type, captured identity, and non-reparse status.
- [x] Compare the marker removal path with independent Windows code paths: `cleanupRecoveryTempsAtRootWithEnumerationHook`, `cleanupHostArgumentTransactionStoreOrphanTemps`, marker reads, marker publication, and directory sync all open the same pinned-root abstraction and close the resulting `os.File` handle. The temp cleanup and staging cleanup paths also perform child unlink operations before closing the root handle.
- [x] This indicates the observed parent-directory `CloseHandle` stall may be a shared pinned-directory-handle lifecycle issue rather than unique to marker removal. It is not proof: these paths may differ in filesystem state, access pattern, or whether the directory contains pending-delete entries.
- [x] The shared close path means a useful discriminating experiment should compare: (1) open/validate/close an otherwise idle pinned directory; (2) open/read/close a child then close the directory; (3) open DELETE child, mark delete, close child, then close directory. Keep each case in an isolated temporary directory and log before/after each close. This can be implemented as Windows-only tests using the existing helpers, without weakening production behavior.
- [ ] Do not change production handle flags or replace `os.File.Close` until the above cases run on the affected Windows filesystem. In particular, do not remove the parent close or ignore close errors.
- Validation: source inspection only; no Go tests executed. CI/Actions excluded.


### 2026-12-28 — Add isolated Windows pinned-directory close probes

- [x] Added Windows-only `TestWindowsPinnedDirectoryCloseStages` in the existing Windows platform test file, with three independent subtests: idle directory open/close; child open/read/close followed by parent close; and DELETE child open/disposition/close followed by parent close.
- [x] Each operation emits a `t.Log` stage marker. Run with `-v` and a bounded Go timeout to identify the last completed native-handle boundary if the affected host stalls.
- [x] The delete case verifies the child pathname is absent after the DELETE handle closes and before the parent directory close, separating namespace completion from the final parent-handle close.
- [ ] Execute on the affected Windows host before changing production handle behavior. Suggested command: `go test . -run '^TestWindowsPinnedDirectoryCloseStages$' -count=1 -v -timeout=60s`; keep the outer command timeout above 75 seconds so the Go timeout stack is retained.
- Validation: source edit only; no Windows runtime available in this environment. No Go tests claimed. CI/Actions excluded.


### 2026-12-28 — Avoid redundant Windows receipt-directory handle close after no-op sync

- [x] Triage the new Windows timeout in `TestMutationBatchReconcilesInOrderAndPersistsEachReceipt`: the stack reaches `FileHostArgumentTransactionMutationReceiptStore.Save -> syncRoot -> syncHostArgumentTransactionStoreDirectory -> dir.Close -> CloseHandle`.
- [x] Confirm Windows reports receipt directory-entry sync as unsupported and `syncWALSnapshotDirectory` is a no-op on `!unix`. The previous receipt `syncRoot` path nevertheless opened a verified directory handle solely to run that no-op and immediately close the handle.
- [x] Change the default receipt `syncRoot` path to skip this redundant open/close when `DirectorySyncSupported()` is false. The Save call sites reach this boundary only after journal reading/validation or publication through the verified pinned-directory path. Explicit injected `syncDirectory` callbacks retain their existing root-validation and error-propagation behavior; platforms with real directory sync retain the platform implementation.
- [x] Existing tests already cover observable injected sync failures, retry after ambiguous publication, directory-sync capability reporting, removed roots, and replacement directories. These paths were reviewed as regression coverage; they were not executed in this environment.
- [ ] Run the focused Windows regression first: `go test . -run '^(TestMutationBatchReconcilesInOrderAndPersistsEachReceipt|TestFileMutationReceiptStoreDirectorySyncCapabilityMatchesPlatformImplementation|TestFileMutationReceiptStoreReportsRemovedDirectory|TestFileMutationReceiptStoreRejectsBackingPathReplacedByFile|TestFileMutationReceiptStoreRejectsBackingDirectoryReplacedByDirectory)$' -count=1 -v -timeout=90s`. Then run the previously added `TestWindowsPinnedDirectoryCloseStages` separately to continue diagnosing the broader CloseHandle issue.
- Validation: remote source change and test-coverage review only. No Go tests executed; Windows runtime is unavailable in this environment. CI/Actions excluded.


### 2026-12-28 — Isolate Windows recovery-epoch child-handle close

- [x] Triage `TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion`: the new stack no longer points at receipt-directory sync. It stops in `readRecoveryEpochFileAtRecoveryRoot` at the deferred `file.Close()`, after the epoch file has been opened relative to the pinned recovery root, metadata-validated, and read.
- [x] Confirm the Windows epoch reader closes the child epoch file before the deferred parent directory handle. The reported stack identifies the child file's `CloseHandle`, not the receipt store's directory-sync path. The earlier receipt sync optimization therefore does not address this independent close boundary.
- [x] Extend `TestWindowsPinnedDirectoryCloseStages` with `read-recovery-epoch-through-pinned-root`, which writes a valid eight-byte epoch counter and invokes the exact production Windows reader. This complements the generic child-read/parent-close probe and isolates the epoch reader's complete open/validate/read/child-close/parent-close sequence.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root$' -count=1 -v -timeout=60s` on the affected Windows host. Compare with the existing `read-child-then-close-directory` subtest and capture the final stage.
- [ ] If the epoch-reader probe hangs, collect a second stack and filesystem/antivirus context before changing handle access flags or replacing `os.File.Close`. Do not skip closing the epoch handle: that would leak handles and weaken lifecycle guarantees.
- Validation: remote source inspection and Windows-only test addition; no Go tests executed here. CI/Actions excluded.
 -count=1 -v -timeout=60s` passed (exit 0). This confirms the corrected stale-owner atomic-host-boundary regression passes independently; it does not validate the full package or the other test that appeared in the earlier timeout stack.
- [ ] Run `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` independently under Go 1.26.5 Windows, then run it together with `TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary`. The second reported test previously appeared in the timeout stack with `(0s)` elapsed and was inside the Windows gate-open syscall when the package-wide 5-minute alarm fired. The report does not establish an isolated hang; use a dedicated timeout before diagnosing a gate deadlock.
- [ ] Re-run the full package suite with a test timeout comfortably above 5 minutes and an outer command timeout that also exceeds it. The user's command wrapper currently reports its own timeout at 5m15s, so a longer Go `-timeout` alone will not help unless the outer execution limit is raised too.
- [x] Review the Windows recovery-gate open path and the existing cancellation regressions. The production opener performs synchronous `NtCreateFile` before the caller's post-open context check; the cancellation-during-open test exercises a deliberately blocked injected opener, not a blocked native filesystem syscall. The reported stack identifies the syscall active at the package alarm, but because the test had just started (`0s`) it does not prove the native open itself hung. Do not alter gate semantics until the second test is run alone with a dedicated timeout and its own elapsed-time/stack evidence.
- Validation: test assertion change committed as `6670fe9`; no test execution occurred in the assistant environment.

## 2026-12-28 — Make Recovery Lease Marker publication platform-API aware

- [x] Audit the complete marker lifecycle after the read/remove hardening. Publication still used `publishRecoveryLeaseMarkerAtRootWithOps` with joined pathnames on every non-Linux/non-Windows Unix target, so the root could be replaced between validation and link creation.
- [x] Add a descriptor-relative Unix publisher for Darwin, DragonFly, FreeBSD, NetBSD, and OpenBSD. It opens and verifies the root directory, creates the private temp entry with `openat(O_CREAT|O_EXCL|O_NOFOLLOW)`, writes and syncs the inode, publishes with no-replace `Linkat`, unlinks the private name relative to the same directory descriptor, and syncs the directory when the platform reports support.
- [x] Narrow the `Linkat` implementation build constraint to the five targets that actually expose `unix.Linkat` in `golang.org/x/sys v0.28.0`.
- [x] Add an AIX/Solaris-specific publisher that retains the existing no-replace path-based fallback. Source inspection found `Openat` and `Unlinkat` declarations but no `Linkat` wrapper for AIX or Solaris in this dependency version; do not make unsupported API calls or claim equivalent root-path race protection on these two targets.
- [x] Add regression tests for successful publication, temp-name cleanup, existing final-name no-replace behavior, and rejection of a replaced root identity.
- [ ] Execute the marker publish/read/remove regressions, full Windows suite, and the seven-target Unix cross-build matrix under Go 1.26.5. The user's last reported command only confirmed `go version`; no project test result has been supplied for these commits.
- Security boundary: descriptor-relative publication is implemented only where `Linkat` is available. AIX/Solaris retain a documented pathname fallback. Descriptor-relative removal still has a final same-name replacement window before `unlinkat`. CI/Actions were not inspected.

## 2026-12-28 — Pin the Unix Recovery Lease Marker root during removals

- [x] Audit the removal path separately from the root-relative reader. The existing `removeRecoveryEntryAtRoot` lived in the generic `!linux && !windows` fallback and used joined pathnames plus `os.Remove`, so Unix root-path replacement could redirect the final unlink despite the newly pinned read path.
- [x] Narrow `host_argument_transaction_recovery_lease_marker_root_fallback.go` to non-Linux/non-Windows/non-listed-Unix targets.
- [x] Add `host_argument_transaction_recovery_lease_marker_remove_unix.go`. It opens and identity-checks the root directory, uses `openat` with `O_NOFOLLOW|O_NONBLOCK` to inspect the entry, verifies inode identity and exact bounded contents, revalidates the root pathname, reopens the entry relative to the pinned directory, and unlinks through `unlinkat`.
- [x] Add deterministic tests for a root replacement after the initial metadata check and a same-content entry replacement. The root replacement must not redirect deletion into the replacement directory; the same-content replacement must not be mistaken for the originally inspected inode.
- [x] Inspect `golang.org/x/sys v0.28.0` Unix syscall declarations: `Openat` and `Unlinkat` are declared for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris. This is source/API inspection only, not cross-compilation.
- [ ] Run the new removal regressions and the complete Unix reader/epoch/receipt test matrix with Go 1.26.5; run the full Windows suite and Unix cross-builds. No tests were executed by the assistant in this iteration.
- Security boundary: descriptor-relative `unlinkat` prevents root pathname replacement from redirecting the operation. A final same-name replacement can still race between the last identity check and `unlinkat`; this fallback therefore retains the trusted, owner-controlled recovery-directory assumption and does not claim an atomic inode-bound unlink. CI/Actions were not inspected.

## 2026-12-28 — Pin the Unix Recovery Lease Marker root during reads

- [x] Inspect the portable `readRecoveryLeaseMarkerAtRoot` path: it validated the root pathname and then reopened the marker by a joined pathname, leaving a root-directory replacement window between validation and entry open.
- [x] Remove the generic pathname-based root-read implementation from `host_argument_transaction_recovery_lease_marker_root_fallback.go` while retaining its portable removal fallback.
- [x] Add `host_argument_transaction_recovery_lease_marker_root_unix.go`: open the store directory, compare the opened directory identity to the expected root, then use `unix.Openat(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; reject non-regular files and retain the 64 KiB bound.
- [x] Preserve the pathname-based root-reader fallback for JS/WASI and other non-Linux/non-Windows/non-Unix targets in `host_argument_transaction_recovery_lease_marker_root_other.go`; the Unix split must not leave those build targets without an implementation.
- [x] Extend the existing Unix marker reader test file with root-relative regular-file, symlink, and FIFO cases; keep tests consolidated within the same module test file.
- [ ] Validate direct and root-relative marker tests on Go 1.26.5 for supported Unix targets and run the full Windows suite. No tests were executed by the assistant in this iteration.
- Verification boundary: implementation and regression tests are committed; compile/runtime success remains unverified. CI/Actions were not inspected.

## 2026-12-28 — Harden portable Unix Recovery Lease Marker reads

- [x] Record the user-reported toolchain: `go1.26.5 windows/amd64`. This confirms Go 1.26 is available on the user's Windows host; it does not establish that the full suite passed or that Unix cross-builds ran.
- [x] Inspect `host_argument_transaction_recovery_lease_marker_read_other.go`: its `Lstat` then `OpenFile` sequence lacked `O_NOFOLLOW` on Unix. A raced symlink could be followed; a raced FIFO was not covered by a portable Unix-specific regression.
- [x] Narrow the generic marker-reader build constraint so AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris select a dedicated Unix implementation while Windows retains the generic implementation.
- [x] Add `host_argument_transaction_recovery_lease_marker_read_unix.go`: preserve the invocation-scoped post-Lstat test hook and identity/size checks, but open with `unix.Open(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; inspect the opened descriptor and reject non-regular files before accepting up to 64 KiB.
- [x] Add `host_argument_transaction_recovery_lease_marker_read_unix_test.go` for exact/over-limit reads, symlink rejection, and FIFO nonblocking behavior.
- [ ] Run the Windows full suite under the user's Go 1.26.5 environment, then run Unix tests and the seven-target Unix cross-build matrix. No test command has been executed by the assistant in this iteration.
- Verification boundary: implementation and tests are committed; source inspection does not establish compilation or runtime success. CI/Actions were not inspected.

## 2026-12-28 — Fix duplicate portable receipt symlink test declaration

- [x] Record the user-reported `go test ./... -json -timeout=300s` compile failure: `TestPortableReceiptJournalReaderRejectsSymlink` was declared both in `host_argument_test.go` and `host_argument_transaction_mutation_receipt_read_other_test.go`; package compilation stopped before running tests (zero failing test cases).
- [x] Keep the existing cross-platform symlink regression in `host_argument_test.go` (it skips Linux, where the portable pathname reader is not used).
- [x] Remove only the duplicate declaration from `host_argument_transaction_mutation_receipt_read_other_test.go`; retain its regular-file and directory rejection coverage.
- [ ] Re-run `go test ./... -json -timeout=300s` under the project's Go 1.26 toolchain and inspect the full JSON output for subsequent compile/runtime failures. The fix is committed remotely, but no local Bash execution is available in this assistant container.
- Verification boundary: this resolves the specific duplicate symbol visible in the supplied compiler diagnostic by source inspection; it is not a test pass. CI/Actions were not inspected.

## 2026-12-28 — Harden portable Unix Recovery Epoch reads

- [x] Re-read the current portable epoch fallback and confirm it still performs pathname-based checks before a potentially blocking open; the fallback read cap is applied only after open succeeds.
- [x] Add `host_argument_transaction_mutation_batch_recovery_epoch_read_unix.go`: open the verified store directory, compare its descriptor identity with the expected root, then use `unix.Openat(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; reject non-regular descriptors before reading at most nine bytes.
- [x] Narrow `host_argument_transaction_mutation_batch_recovery_epoch_read_fallback.go` so the Unix implementation owns AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris targets while Linux and Windows keep their existing specialized implementations.
- [x] Add `host_argument_transaction_mutation_batch_recovery_epoch_read_unix_test.go` covering regular-file reads and the nine-byte bound, symlink rejection, and nonblocking FIFO rejection. The test uses the existing x/sys Unix dependency; no unrelated production abstraction was introduced.
- [ ] Run the new Unix epoch tests, receipt reader tests, epoch high-water/corruption tests, and Go 1.26 cross-builds on all affected targets. No Bash test command ran because this execution container has no checkout and only Go 1.23.2.
- Verification boundary: source edits were committed to `main`; implementation and tests have not been compiled or executed here. Do not report tests as passing. CI/Actions were not inspected.


## 2026-12-28 — Implement nonblocking Unix receipt journal open

- [x] Reconfirm `main` as the only branch used for this iteration. Existing non-main branches were left untouched.
- [x] Replace the Unix receipt-reader path's `Lstat` + blocking `os.Open` sequence with `unix.Open(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; inspect the opened descriptor and reject non-regular files before reading the bounded journal frame.
- [x] Scope the generic pathname reader to targets outside the Unix build-tag set, so Unix targets select the nonblocking implementation while Linux retains its existing specialized implementation.
- [x] Reuse the existing `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking` in `host_argument_transaction_mutation_receipt_read_other_unix_test.go`; no new test file was created.
- [ ] Run the FIFO regression, receipt frame/corruption tests, and cross-builds for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris using Go 1.26. The existing regression is present but has not been executed in this environment.
- [ ] Review whether the same portable fallback risk in Recovery Epoch warrants a corresponding capability split after receipt-reader validation.
- Verification boundary: source changes are committed; no Bash test, vet, or cross-build ran. Do not report the regression as passing. CI/Actions were not inspected.


## 2026-12-28 — Recheck remote main and strengthen stale-lease handoff evidence

- [x] Reconfirm the remote default branch is `main`; branch listing also shows an existing `test/gosub-three-level-loop-boundaries` branch. Leave it untouched; all ongoing work remains restricted to `main`. Latest reviewed code/test change remains `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`.
- [x] Inspect commit `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`: it strengthens `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` to require the precise `ErrHostArgumentTransactionMutationReceiptStaleEpoch` from the predecessor's `Release()`, and compares successor marker bytes before/after the stale release before validating the successor lease. This is test-only; no production behavior changed in that commit.
- [x] Re-read the updated integration test in `host_argument_test.go` and confirm its assertions cover durable receipt state/epoch, stale predecessor Save rejection, exact stale Release classification, byte-for-byte successor marker preservation, and successor lease validity.
- [ ] Execute `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` and adjacent lease lifecycle tests on Go 1.26 in the supported Bash environment. Source inspection is not a test pass.
- [ ] Keep the Go 1.26 environment gate open: this execution environment has Go 1.23.2, no repository checkout, and DNS resolution for `github.com` fails. A direct Bash `git ls-remote` attempt exited 128 with `Could not resolve host: github.com`; do not claim local Git status, tests, or commits.
- [ ] Resume with the active validation sequence above once a Go 1.26 checkout is available. Do not make production changes without a reproducible defect and runtime evidence.
- Verification boundary: no project test or vet command ran in this iteration. CI/Actions were not inspected.

---

## 2026-12-28 — Audit file-backed recovery lease release fencing

- [x] Recheck repository metadata: default branch is `main`; the remote branch listing contains `main` and an existing `test/gosub-three-level-loop-boundaries`. Do not create, switch to, modify, or delete the latter; this workflow remains on `main`.
- [x] Review `host_argument_transaction_mutation_batch_recovery_lease.go` acquisition and release paths. Acquisition checks for an existing marker before allocating a fencing epoch, allocates the epoch before marker publication, publishes with no-replace semantics, and syncs the directory before returning the lease.
- [x] Review `fileHostArgumentTransactionMutationBatchRecoveryLease.Release`: it serializes through the operation gate; distinguishes an unexpected missing marker from a same-call unlink awaiting directory-sync retry; validates a changed marker as a newer owner only when identity fields match and the successor epoch is greater; refuses to remove a changed marker; and marks the lease released only after directory sync succeeds.
- [x] Cross-check the existing takeover regression in `host_argument_test.go`: stale predecessor Release must return the stale-epoch sentinel, leave successor marker bytes unchanged, and leave the successor lease valid.
- [ ] Execute the takeover regression plus missing-marker, directory-sync retry, stale-cleanup audit, and concurrent Release lifecycle tests with Go 1.26. Static source review is not runtime verification.
- [ ] Environment gate remains open: this Bash environment has Go 1.23.2, no local checkout, and failed GitHub DNS resolution. No project test, vet, or build ran in this iteration.
- Review outcome: no reproducible production defect established; do not change lease implementation without runtime evidence. CI/Actions remain excluded.

---

## 2026-12-28 — Review fencing-epoch readers and platform implementations

- [x] Inspect the Linux epoch reader and writer in `host_argument_transaction_mutation_batch_recovery_epoch_read_linux.go` and `host_argument_transaction_mutation_batch_recovery_epoch_write_linux.go`. Directory-relative `openat` uses `O_NOFOLLOW|O_NONBLOCK`, verifies regular-file type before reading, and caps the counter read at nine bytes; publication stages and syncs the eight-byte counter before rename and directory sync.
- [x] Inspect Windows epoch reader: it opens relative to the verified store directory, rejects directory/reparse attributes and non-regular handles, and limits reads to nine bytes.
- [x] Identify an additional portable-fallback hardening target in `host_argument_transaction_mutation_batch_recovery_epoch_read_fallback.go` / `host_argument_transaction_mutation_batch_recovery_epoch_write_fallback.go`: the reader performs `Lstat` followed by blocking pathname `Open`, then `SameFile`; a hostile replacement with a FIFO between those calls can block before descriptor validation. The fallback does cap bytes after opening, but that does not prevent the open-time race.
- [ ] Add a deterministic, bounded regression for epoch-reader path replacement where supported, and evaluate a platform-safe nonblocking/no-follow fallback or explicitly document the residual race on platforms without such primitives. Do not claim the Lstat/Open check removes the race.
- [ ] Run epoch corruption, symlink, FIFO, and high-water persistence tests on native Go 1.26 targets, including the portable fallback target.
- Review outcome: Linux and Windows reader paths appear bounded and reject special files based on source inspection; portable fallback retains a check-to-open race. No production edit made because target-platform reproduction and validation are unavailable in this environment. CI/Actions remain excluded.

---

## 2026-12-28 — Tighten portable epoch-reader regression scope

- [x] Inspect the existing `TestRecoveryEpochReadUsesOpenedRootAndRejectsSymlink` and `TestRecoveryEpochReadRejectsReplacementRootIdentity` coverage in `host_argument_test.go`: they verify regular-file reads, symlink rejection, and replacement-root identity, but do not exercise FIFO/special-file substitution or the Lstat-to-open race.
- [x] Confirm the generic `readRecoveryEpochFile` implementation uses `os.Lstat`, then blocking `os.Open`, then descriptor `Stat`/`SameFile`, and only afterward performs a 9-byte bounded read. Therefore the size bound does not mitigate a FIFO blocking during `Open`.
- [x] Distinguish the platform paths: Linux and Windows route through their own descriptor-relative implementations; the `!linux && !windows` path delegates to the generic pathname reader. The concern is specifically the portable fallback and any other caller of the generic helper, not the Linux/Windows specialized reader.
- [ ] Add a fallback-target FIFO test that runs the reader in a subprocess with a hard timeout (avoid leaking a permanently blocked goroutine); include replacement-race coverage if a deterministic injection seam can be introduced without weakening production behavior.
- [ ] Decide per supported fallback OS whether a native nonblocking/no-follow implementation can be provided; otherwise document the residual race as a platform limitation rather than asserting that `Lstat`/`SameFile` closes it.
- Validation status: source inspection only; no Go 1.26 runtime tests or cross-builds executed in this environment. CI/Actions remain excluded.

---

## 2026-12-28 — Review portable WAL snapshot-open race coverage

- [x] Inspect the portable WAL fallback in `host_argument_transaction_registry_wal_fs_other.go`: `openHostArgumentTransactionWALSnapshotWithHook` performs `Lstat`, then blocking `os.Open`, then descriptor/path identity checks. As with the epoch fallback, the later `SameFile` checks cannot prevent a FIFO substituted between the first two operations from blocking in `Open`.
- [x] Inspect `host_argument_transaction_registry_wal_other_test.go`: deterministic regular-file replacement tests exist for WAL and snapshot opens, but no FIFO replacement test currently exercises the snapshot-open boundary.
- [x] Inspect `host_argument_transaction_registry_wal_unix_fallback_test.go`: it already covers FIFO replacement during snapshot-temp cleanup using `O_NONBLOCK`; that is a separate path and does not cover portable snapshot opening.
- [ ] Add a subprocess-bounded FIFO replacement regression for `openHostArgumentTransactionWALSnapshotWithHook` on a target using `host_argument_transaction_registry_wal_fs_other.go`; preserve the existing deterministic regular-file replacement test.
- [ ] Evaluate whether each remaining fallback target can use a platform-specific nonblocking/no-follow open primitive. Do not change the shared fallback to a platform-specific syscall without build-tag isolation and native target validation.
- Validation status: source/test inspection only; no Go 1.26 test or cross-build executed. CI/Actions remain excluded.

---

## 2026-12-28 — Refine fallback FIFO scope and existing test patterns

- [x] Recheck build constraints before generalizing the WAL snapshot finding: `host_argument_transaction_registry_wal_fs_other.go` is selected only when the target is not Linux, Windows, Darwin, FreeBSD, OpenBSD, NetBSD, DragonFly, AIX, or Solaris. Darwin/BSD/AIX/Solaris have dedicated descriptor-relative snapshot readers; the pathname fallback finding must not be attributed to those targets.
- [x] Confirm the recovery epoch reader fallback is broader (`!linux && !windows`) and therefore remains a separate, wider portability concern than the WAL snapshot fallback.
- [x] Inspect the existing Unix receipt-journal FIFO regression in `host_argument_transaction_mutation_receipt_read_other_unix_test.go`: it uses a bounded wait and opens a FIFO writer after timeout to release a potentially blocked reader before failing. This is a useful cleanup pattern, but it is not a subprocess hard-timeout test and does not exercise WAL/epoch snapshot paths.
- [x] Resolve the WAL `fs_other` target set using `go tool dist list` plus Go build-tag aliases: after Android→Linux, iOS→Darwin, and illumos→Solaris matching, the remaining targets are `js`, `plan9`, and `wasip1`. These do not provide a POSIX named-pipe test target; do not add an inapplicable FIFO regression to this fallback. Preserve deterministic regular-file replacement coverage instead.
- [ ] For the broader epoch fallback, split Unix-like targets from non-Unix targets if introducing `O_NONBLOCK|O_NOFOLLOW` via `x/sys/unix`; preserve a portable implementation for targets without those flags and state its limits.
- Validation status: build-tag and source inspection only; no Go 1.26 native test or cross-build executed. CI/Actions remain excluded.

---

## 2026-12-28 — Correct WAL fallback FIFO target assumptions

- [x] Use Bash `go tool dist list` and `go help buildconstraint` to resolve implicit GOOS aliases: Android also matches Linux, iOS also matches Darwin, and illumos also matches Solaris.
- [x] Derive the actual `host_argument_transaction_registry_wal_fs_other.go` target set from its build constraint: among the listed GOOS values, only `js`, `plan9`, and `wasip1` remain. The earlier suggestion to target illumos for this fallback was incorrect because illumos selects the Solaris implementation.
- [x] Correct the active queue: do not add a POSIX FIFO regression to the WAL `fs_other` target set. Keep its deterministic regular-file replacement coverage; prioritize FIFO tests for the broader epoch fallback only on Unix-like targets that can create named pipes.
- [ ] Split the epoch fallback by supported OS capability and add a FIFO-safe reader implementation for applicable Unix targets; retain an explicit conservative fallback for targets without the required open flags/APIs.
- Validation boundary: only Go toolchain metadata/build-tag resolution was run under local Go 1.23.2. No repository checkout, project test, cross-build, or production edit. Go 1.26 environment gate remains open; CI/Actions excluded.

---

## 2026-12-28 — Identify an existing Unix FIFO regression failure in receipt reading

- [x] Re-read `host_argument_transaction_mutation_receipt_read_other.go`: its `!linux` implementation performs `Lstat` followed by blocking `os.Open`, then validates descriptor identity. A FIFO substituted before/during the open can block before the later checks.
- [x] Re-read `host_argument_transaction_mutation_receipt_read_other_unix_test.go`: `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking` runs that reader against a FIFO and waits two seconds. On timeout it opens a writer to release the blocked reader, then calls `t.Fatal`. Thus the test is a failure detector, not evidence that the current reader passes; source inspection predicts a failure on FIFO-capable targets selecting the `!linux` reader.
- [x] Confirm the existing Unix test's target set (`aix || darwin || dragonfly || freebsd || netbsd || openbsd || solaris`) and that the repository already depends on `golang.org/x/sys/unix`. Existing Darwin/BSD/AIX/Solaris WAL implementations demonstrate descriptor-relative `openat` and nonblocking/no-follow flags on several of those targets, but do not by themselves prove every Unix target's exact API availability.
- [x] Reconfirm the Recovery Epoch fallback has the same Lstat-to-blocking-Open weakness, with broader `!linux && !windows` selection; its generic helper additionally caps the read at nine bytes only after open succeeds.
- [ ] Fix the Unix receipt reader with a platform-scoped nonblocking/no-follow open, validate regular-file type before reading, and retain the existing frame-size validation. Keep a separate conservative reader for targets without those primitives.
- [ ] Apply the same capability split to Recovery Epoch reader; use directory-relative open where supported and preserve the nine-byte bound.
- [ ] Run `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking`, receipt corruption/frame-boundary tests, and epoch symlink/FIFO/high-water tests natively on Go 1.26 for each affected target. Do not mark these tests passing from static inspection.
- Finding classification: deterministic source-level defect in the current Unix receipt reader/test contract; runtime test has not been executed in this environment. No production code changed in this review because no Go 1.26 checkout/native Unix runner is available. CI/Actions excluded.

---

## Latest source-review notes (2026-12-28)


### 2026-12-28 — Recheck Windows root-relative recovery-gate open and timeout coverage

- [x] Re-read `openWindowsRecoveryGateAtRoot`: it pins the verified root directory handle, uses relative `NtCreateFile` with `FILE_OPEN_REPARSE_POINT` and no delete sharing, then verifies the returned handle is a regular non-reparse disk file. Existing-entry handling is an exclusive `FILE_CREATE` followed by `FILE_OPEN` on the name-collision path; it does not block on the package-local semaphore while the OS lock is held.
- [x] Re-read `acquireHostArgumentTransactionMutationBatchRecoveryGateWithOpener`: local semaphore wait is context-selectable; the native open itself is synchronous and has no cancellation primitive in this wrapper; after open, cancellation is checked before attempting the nonblocking OS lock and again after lock/identity validation.
- [x] Confirm existing coverage includes root replacement rejection, regular gate creation, root-relative competing-process serialization, and injected opener/validation cancellation cleanup. The injected opener test does not establish cancellation of a blocked native `NtCreateFile` call.
- [x] Review conclusion: no deterministic source-level deadlock was established. The reported stack's `0s` elapsed time remains consistent with the suite-wide timeout firing as this test began. Do not add an async goroutine wrapper around the native open: without a cancellable kernel operation that could leak a blocked goroutine and file/root handles.
- [ ] Obtain isolated Go 1.26.5 Windows results for `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` and `TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary`; if the former still hangs, capture its own timeout stack and elapsed time before changing native gate behavior.
- Validation: GitHub source review only. No local checkout, Windows runtime, Go 1.26.5 execution, or cross-build was available in this session. CI/Actions remain excluded.


### 2026-12-28 — Verify ambiguous recovery-lease publication failure contract

- [x] Re-read `TestRecoveryLeaseAcquireUsesInjectedDirectorySyncBoundary` and the `Acquire` publication sequence. The existing contract intentionally returns no lease when the post-publication directory sync fails, while retaining the visible marker: the sync result is ambiguous, so the store must fail closed rather than silently roll back ownership state.
- [x] Confirm the regression test requires explicit, externally verified stale-owner cleanup before that marker can be reclaimed. This is deliberate crash-safety behavior, not an orphan that may be automatically deleted or a safe case for Acquire to return a lease alongside an error.
- [x] Confirm the epoch sync-failure regression separately consumes the uncertain epoch and ensures the next acquisition advances to the next value instead of reusing it.
- [ ] Keep native Go 1.26.5 execution of the lease publication, epoch high-water, and Windows takeover regressions as an open validation gate; source inspection does not establish runtime success.
- Validation: existing test and production source reviewed on GitHub; no code changed and no test executed in this session. CI/Actions remain excluded.


### 2026-12-28 — Bind lease release authorization to an intact stale-cleanup audit

- [x] Re-read the release path: when the active marker is absent, a lease object may complete release only after finding a verified stale-cleanup audit bound to the exact original marker digest and operation identity.
- [x] Add `TestRecoveryLeaseReleaseRejectsTamperedStaleCleanupAudit`: acquire a lease, perform explicitly verified stale cleanup, alter the persisted audit's marker digest, and assert that the old lease's `Release` fails with the stale-epoch error instead of accepting the altered evidence.
- [ ] Run this regression together with `TestVerifiedStaleLeaseCleanupWaitsForInFlightReceiptPublication`, `TestMutationBatchRecoveryLeaseReleaseRejectsUnexpectedMissingMarker`, and the two Windows takeover/fencing regressions on Go 1.26.5.
- Validation: test added by source update only; it has not been executed in this environment. No claim of test success. CI/Actions remain excluded.


### 2026-12-28 — Reject ambiguous stale-cleanup audit JSON

- [x] Re-read the cleanup-audit reader and compare its decoder with the lease-marker decoder. The marker decoder rejects duplicate keys, unknown fields, and trailing JSON, but cleanup audits used permissive `json.Unmarshal`, which silently accepts duplicate keys and unknown fields.
- [x] Add a dedicated strict cleanup-audit decoder. It rejects duplicate keys (including case-insensitive aliases accepted by encoding/json), non-object roots, trailing JSON, and unknown fields before returning audit evidence.
- [x] Route stale-cleanup audit verification through the strict decoder; malformed evidence now fails closed rather than being interpreted using encoding/json's last-key-wins behavior.
- [x] Add focused regressions for valid audit JSON, duplicate keys, case-insensitive duplicate aliases, unknown fields, and trailing JSON in the existing consolidated `host_argument_test.go`.
- [ ] Execute the focused decoder and stale-cleanup release regressions under Go 1.26.5, followed by the relevant lease tests and full package suite. This environment has no repository checkout and cannot run the required native Windows validation.
- Validation: source and test changes committed directly to `main`; no local Bash test was run. CI/Actions remain excluded.


### 2026-12-28 — Record Windows Recovery Lease Release timeout after publisher-error regression

- [x] Record the user-reported `go test ./... -json -timeout=300s` result: exit 1 after the five-minute package timeout, with `TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError` as the only reported active test.
- [x] Trace the supplied stack to `lease.Release()` -> `removeRecoveryEntryAtRoot` -> deferred `dir.Close()` -> Windows `CloseHandle` at `host_argument_transaction_recovery_lease_marker_root_windows.go:77`. The publisher callback and its injected error assertions occur before the deferred Release, so the evidence localizes the stall to cleanup after publication-error propagation, not to the publisher callback.
- [x] Inspect the Windows removal implementation: it opens a read-only child handle, verifies exact bytes and identity, reopens the same entry with DELETE access, marks that handle for deletion, closes the child handle, then returns through the directory-handle close defer. The stack alone does not establish whether the kernel close is blocked by pending deletion, a filesystem/filter driver, or another Windows handle interaction.
- [ ] Re-run `go test . -run '^TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError$' -count=1 -v -timeout=45s` on Go 1.26.5 Windows with an outer command timeout above 60 seconds, preserving the complete stack if it reproduces.
- [ ] Run the successful Windows root-relative marker removal regression `TestRecoveryLeaseMarkerRootReadAndRemove` independently. Do not use `TestRecoveryLeaseMarkerRootRemovalRejectsReplacedContents` as the unlink-path probe: it rejects changed bytes before reaching the delete operation and therefore cannot exercise the hanging successful-removal path. Then run the Release regression independently to distinguish low-level removal from lease lifecycle.
- [ ] Add narrowly scoped phase diagnostics or an injectable close boundary only after the isolated run confirms the exact blocking phase; do not weaken pinned-root deletion, skip closing handles, or change publisher error propagation as a speculative workaround.
- Validation: user-reported full-suite run failed by timeout; no local checkout or Windows runtime is available in the assistant execution container. No test pass is inferred. CI/Actions remain excluded.


### 2026-12-28 — Correct the Windows marker-removal isolation probe

- [x] Inspect the existing positive-path regression `TestRecoveryLeaseMarkerRootReadAndRemove`: it writes a marker, reads it, calls `removeRecoveryEntryAtRoot` with matching bytes, and verifies the entry is absent. This is the correct isolated probe for the successful unlink path.
- [x] Correct the prior diagnostic recommendation: `TestRecoveryLeaseMarkerRootRemovalRejectsReplacedContents` intentionally supplies mismatching expected bytes and returns before opening the DELETE handle or calling `NtSetInformationFile`; it cannot reproduce a hang at the directory-handle close after successful deletion.
- [ ] Run `go test . -run '^TestRecoveryLeaseMarkerRootReadAndRemove$' -count=1 -v -timeout=45s` on Go 1.26.5 Windows. If it times out at the same directory CloseHandle, the problem is in the low-level successful removal path and not specific to Lease.Release.
- [ ] If the positive low-level removal test passes, run `go test . -run '^TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError$' -count=1 -v -timeout=45s` and compare the Release path. Keep the outer shell/reply timeout above 60 seconds so the Go timeout stack is preserved.
- Validation: source/test inspection only; no local checkout or Windows runtime is available here. No tests executed. CI/Actions remain excluded.


### 2026-12-28 — Confirm the Go 1.26.5 Windows close boundary

- [x] Inspect the Go 1.26.5 Windows runtime source used by the reported toolchain. `internal/poll.(*FD).Close` decrements the descriptor reference and waits for destruction; `FD.destroy` unregisters the poller and calls `syscall.CloseHandle` for ordinary file handles. This is consistent with the supplied stack and confirms the observed block is inside the native handle-close call, not in the lease mutex, marker read, or Go file I/O path.
- [x] Re-check `removeRecoveryEntryAtRoot`: the read handle is explicitly closed before the delete-capable handle is opened; the delete-capable child handle is explicitly closed after the synchronous `NtSetInformationFile(FileDispositionInformation)` call; only then does the deferred parent directory handle close run. The source uses a synchronous child handle and validates the NTSTATUS/IO_STATUS_BLOCK, but source inspection cannot establish why the filesystem blocks while closing the parent handle.
- [ ] Use the positive-path test `TestRecoveryLeaseMarkerRootReadAndRemove` as the first Windows isolation run, then compare with `TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError`. If the positive-path test reproduces, add phase-level test instrumentation around directory open, child open/read/close, disposition call, delete-handle close, and parent close before changing production behavior.
- Validation: Go 1.26.5 runtime source and repository source inspected remotely; no project tests executed because this environment has no checkout or Windows runtime. No production change is justified yet. CI/Actions remain excluded.


### 2026-12-28 — Review Go os.File wrapping of native Windows directory handles

- [x] Trace the directory-handle construction in `openHostArgumentTransactionStoreDirectoryPlatform`: `CreateFile` returns a synchronous directory handle, `os.NewFile` wraps it, metadata and reparse-point checks run, and callers later pass `dir.Fd()` as `OBJECT_ATTRIBUTES.RootDirectory` to synchronous `NtCreateFile` calls.
- [x] Compare with Go 1.26.5 Windows `os.File.Fd` and `internal/poll.FD.Close/destroy`: `Fd` disassociates the handle from IOCP before exposing it; Close waits for FD destruction, which ultimately invokes `CloseHandle`. No project-owned asynchronous operation or outstanding read on the parent directory handle is apparent in the inspected removal path.
- [x] This reduces (but does not eliminate) the likelihood that an outstanding Go file-I/O operation is keeping the parent directory descriptor alive. It does not explain a native `CloseHandle` stall, and it is not sufficient evidence to change the handle wrapper or bypass `os.File.Close`.
- [ ] On the affected Windows host, run `TestRecoveryLeaseMarkerRootReadAndRemove` first. If it reproduces, instrument only the test path with phase logs immediately before/after directory open, child read close, DELETE-handle open, `NtSetInformationFile`, DELETE-handle close, and parent close. Capture whether the native call returns and whether the child entry is absent before the parent close.
- Validation: remote source review only; no Go tests executed. No production changes. CI/Actions excluded.


### 2026-12-28 — Corrected Windows os.File runtime interpretation

- [x] Inspect Go 1.26.5 `internal/syscall/windows.IsNonblock`: it queries `FileModeInformation` with `NtQueryInformationFile` and classifies handles carrying synchronous-I/O mode bits as blocking.
- [x] The project's directory `CreateFile` flags do not include `FILE_FLAG_OVERLAPPED`, and the native child opens explicitly request `FILE_SYNCHRONOUS_IO_NONALERT`. Therefore `os.NewFile` wraps these as blocking handles; subsequent `dir.Fd()` does not disassociate an IOCP association because the descriptor is not pollable/overlapped. Correct the earlier shorthand that implied this path necessarily disassociates IOCP.
- [x] Go's `os.NewFile` does perform the `IsNonblock` query during wrapping, but that occurs immediately after handle creation, before this path issues child operations. The supplied hang stack is later in `CloseHandle`; there is no evidence that the initial mode query is the reported blocking point.
- [ ] Keep the next experiment unchanged: run the positive-path `TestRecoveryLeaseMarkerRootReadAndRemove` on the affected Windows host; if it reproduces, collect phase logs around the native operations before making a production change.
- Validation: Go 1.26.5 source inspection and repository source inspection only; no project tests executed. No production changes. CI/Actions excluded.


### 2026-12-28 — Cross-path check of Windows pinned-directory close

- [x] Confirm the pinned root is opened by `CreateFile` with read-attributes, synchronize, list-directory, and add-file access, shared read/write/delete, and backup-semantics plus open-reparse-point flags. It is then checked for directory type, captured identity, and non-reparse status.
- [x] Compare the marker removal path with independent Windows code paths: `cleanupRecoveryTempsAtRootWithEnumerationHook`, `cleanupHostArgumentTransactionStoreOrphanTemps`, marker reads, marker publication, and directory sync all open the same pinned-root abstraction and close the resulting `os.File` handle. The temp cleanup and staging cleanup paths also perform child unlink operations before closing the root handle.
- [x] This indicates the observed parent-directory `CloseHandle` stall may be a shared pinned-directory-handle lifecycle issue rather than unique to marker removal. It is not proof: these paths may differ in filesystem state, access pattern, or whether the directory contains pending-delete entries.
- [x] The shared close path means a useful discriminating experiment should compare: (1) open/validate/close an otherwise idle pinned directory; (2) open/read/close a child then close the directory; (3) open DELETE child, mark delete, close child, then close directory. Keep each case in an isolated temporary directory and log before/after each close. This can be implemented as Windows-only tests using the existing helpers, without weakening production behavior.
- [ ] Do not change production handle flags or replace `os.File.Close` until the above cases run on the affected Windows filesystem. In particular, do not remove the parent close or ignore close errors.
- Validation: source inspection only; no Go tests executed. CI/Actions excluded.


### 2026-12-28 — Add isolated Windows pinned-directory close probes

- [x] Added Windows-only `TestWindowsPinnedDirectoryCloseStages` in the existing Windows platform test file, with three independent subtests: idle directory open/close; child open/read/close followed by parent close; and DELETE child open/disposition/close followed by parent close.
- [x] Each operation emits a `t.Log` stage marker. Run with `-v` and a bounded Go timeout to identify the last completed native-handle boundary if the affected host stalls.
- [x] The delete case verifies the child pathname is absent after the DELETE handle closes and before the parent directory close, separating namespace completion from the final parent-handle close.
- [ ] Execute on the affected Windows host before changing production handle behavior. Suggested command: `go test . -run '^TestWindowsPinnedDirectoryCloseStages$' -count=1 -v -timeout=60s`; keep the outer command timeout above 75 seconds so the Go timeout stack is retained.
- Validation: source edit only; no Windows runtime available in this environment. No Go tests claimed. CI/Actions excluded.


### 2026-12-28 — Avoid redundant Windows receipt-directory handle close after no-op sync

- [x] Triage the new Windows timeout in `TestMutationBatchReconcilesInOrderAndPersistsEachReceipt`: the stack reaches `FileHostArgumentTransactionMutationReceiptStore.Save -> syncRoot -> syncHostArgumentTransactionStoreDirectory -> dir.Close -> CloseHandle`.
- [x] Confirm Windows reports receipt directory-entry sync as unsupported and `syncWALSnapshotDirectory` is a no-op on `!unix`. The previous receipt `syncRoot` path nevertheless opened a verified directory handle solely to run that no-op and immediately close the handle.
- [x] Change the default receipt `syncRoot` path to skip this redundant open/close when `DirectorySyncSupported()` is false. The Save call sites reach this boundary only after journal reading/validation or publication through the verified pinned-directory path. Explicit injected `syncDirectory` callbacks retain their existing root-validation and error-propagation behavior; platforms with real directory sync retain the platform implementation.
- [x] Existing tests already cover observable injected sync failures, retry after ambiguous publication, directory-sync capability reporting, removed roots, and replacement directories. These paths were reviewed as regression coverage; they were not executed in this environment.
- [ ] Run the focused Windows regression first: `go test . -run '^(TestMutationBatchReconcilesInOrderAndPersistsEachReceipt|TestFileMutationReceiptStoreDirectorySyncCapabilityMatchesPlatformImplementation|TestFileMutationReceiptStoreReportsRemovedDirectory|TestFileMutationReceiptStoreRejectsBackingPathReplacedByFile|TestFileMutationReceiptStoreRejectsBackingDirectoryReplacedByDirectory)$' -count=1 -v -timeout=90s`. Then run the previously added `TestWindowsPinnedDirectoryCloseStages` separately to continue diagnosing the broader CloseHandle issue.
- Validation: remote source change and test-coverage review only. No Go tests executed; Windows runtime is unavailable in this environment. CI/Actions excluded.


### 2026-12-28 — Isolate Windows recovery-epoch child-handle close

- [x] Triage `TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion`: the new stack no longer points at receipt-directory sync. It stops in `readRecoveryEpochFileAtRecoveryRoot` at the deferred `file.Close()`, after the epoch file has been opened relative to the pinned recovery root, metadata-validated, and read.
- [x] Confirm the Windows epoch reader closes the child epoch file before the deferred parent directory handle. The reported stack identifies the child file's `CloseHandle`, not the receipt store's directory-sync path. The earlier receipt sync optimization therefore does not address this independent close boundary.
- [x] Extend `TestWindowsPinnedDirectoryCloseStages` with `read-recovery-epoch-through-pinned-root`, which writes a valid eight-byte epoch counter and invokes the exact production Windows reader. This complements the generic child-read/parent-close probe and isolates the epoch reader's complete open/validate/read/child-close/parent-close sequence.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root$' -count=1 -v -timeout=60s` on the affected Windows host. Compare with the existing `read-child-then-close-directory` subtest and capture the final stage.
- [ ] If the epoch-reader probe hangs, collect a second stack and filesystem/antivirus context before changing handle access flags or replacing `os.File.Close`. Do not skip closing the epoch handle: that would leak handles and weaken lifecycle guarantees.
- Validation: remote source inspection and Windows-only test addition; no Go tests executed here. CI/Actions excluded.


## 2026-12-28 — Record atomic host-boundary fencing regression pass

- [x] Record the user-reported Bash result under Go 1.26.5 Windows: `go test . -run '^TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary$' -count=1 -v -timeout=60s` passed with exit 0.
- [x] User-reported independent predecessor-lease test passed (exit 0): `go test . -run '^TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover$' -count=1 -v -timeout=60s`.

## 2026-12-28 — Record combined stale-owner fencing regressions pass

- [x] User-reported Go 1.26.5 Windows Bash result: `go test . -run '^(TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary|TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover)$' -count=1 -v -timeout=120s` passed (exit 0).
- [x] Both stale-owner regressions pass together in one package process, covering atomic Host-boundary fencing and predecessor lease rejection after takeover.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root$' -count=1 -v -timeout=60s` on the affected Windows host; capture the final `stage:` log.
- [ ] Re-run the full suite only after confirming local branch/worktree state and arranging an outer Bash timeout longer than the Go test timeout.
- Validation: user-reported local Bash test passed (exit 0); no test was run in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Propagate Windows Recovery Epoch close errors

- [x] Review the Windows Recovery Epoch reader against adjacent pinned-root readers and find that its two deferred `Close()` calls silently discarded errors.
- [x] Change the reader to use named return values and join child-file and parent-directory close failures into the returned error, preserving the child-before-parent close order and existing bounded read/identity checks.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root$' -count=1 -v -timeout=60s` on Go 1.26.5 Windows. This diagnostic is still needed to determine whether native `CloseHandle` blocks; propagating returned close errors does not fix or explain a blocking close.
- [ ] Run the focused Recovery Epoch reader, recovery lease reopen/retry, and Windows package regressions after the close-stage probe.
- Validation: source change committed; no Bash tests executed in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Propagate Unix epoch and receipt journal close errors

- [x] Review portable Unix Recovery Epoch and Receipt Journal readers after the Windows close-error hardening; both silently discarded file close failures, and the epoch reader also discarded pinned-root directory close failures.
- [x] Update the Unix Recovery Epoch reader to join file and directory close failures into its named return error while preserving descriptor-relative `openat`, `O_NOFOLLOW`, `O_NONBLOCK`, regular-file validation, and the nine-byte read bound.
- [x] Update the portable Unix Receipt Journal reader to join file close failures into its named return error while preserving `O_NOFOLLOW`, `O_NONBLOCK`, regular-file validation, and frame validation.
- [ ] Run Unix reader tests and cross-builds for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris with Go 1.26.5; no runtime or cross-build validation was available in the assistant environment.
- [ ] Run the Windows pinned-root close probe to determine whether the reported native `CloseHandle` block reproduces after the close-error propagation change.
- Validation: source changes committed; no Bash tests executed in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Complete close-error propagation across pinned Unix readers

- [x] Continue the Unix descriptor-reader audit: the transaction-store reader silently discarded both child-file and pinned-directory close failures; the Recovery Lease Marker root reader discarded its pinned-directory close failure; the descriptor-relative marker publisher discarded its pinned-directory close failure.
- [x] Join those close failures into named return errors with `errors.Join`, preserving existing read, validation, publication, and sync errors. The transaction-store reader retains child-before-parent close order.
- [ ] Run the portable Unix reader and recovery-marker regression suites and the seven-target Go 1.26.5 cross-build matrix; execution remains pending in the user's environment.
- Validation: source changes committed directly to `main`; no Bash tests or cross-builds executed in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Extend close-error handling to Linux readers and Unix marker removal

- [x] Audit Linux-specific Receipt Journal and Recovery Epoch readers; both still discarded child-file close errors despite the portable Unix equivalents being hardened.
- [x] Join Linux child-file close failures into returned errors while preserving `O_NOFOLLOW`, `O_NONBLOCK`, regular-file checks, frame validation, and the nine-byte epoch read bound.
- [x] Audit descriptor-relative Unix Recovery Lease Marker removal; it reported child descriptor errors but discarded the pinned root directory close failure. Join that failure into the removal result without changing unlink ordering or identity checks.
- [ ] Run Linux and portable Unix reader/marker regression tests under Go 1.26.5, then execute the AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris cross-build matrix.
- [ ] Run the Windows pinned-root Recovery Epoch close probe; this remains independent and unverified.
- Validation: three source changes committed directly to `main`; no local Bash tests or cross-builds executed in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Finish Linux Recovery Lease Marker reader/publisher close handling

- [x] Audit Linux-specific marker operations after the cross-platform reader changes. The pathname marker reader discarded its file close error; the pinned-root marker reader discarded both child-file and directory close errors; the publisher discarded directory close errors and deferred temp-file close failures on early exits.
- [x] Join close failures into named return errors for both Linux marker readers and the publisher. Track whether the temp file has already been explicitly closed so the deferred cleanup does not treat a second `Close` as a new failure; preserve the original explicit close error when it occurs.
- [x] Also harden the standalone Linux recovery-epoch counter reader to propagate its file close error.
- [ ] Run Linux marker/epoch/receipt regression tests and the full package suite under Go 1.26.5; no test execution occurred in the assistant environment.
- [ ] Run the Windows pinned-root epoch close probe and the seven supported Unix cross-builds; both remain pending.
- Validation: four Linux production files updated and verified on remote `main`; CI/Actions excluded.


## 2026-12-28 — Reassess Recovery Epoch close stall and Linux marker publisher cleanup

- [x] Reconfirm the active remote development ref is `main` at `23ac86a93715a984e2c3c1d2a646a1e82bc727db`; no other branch was selected or modified.
- [x] Inspect the Windows pinned-root Recovery Epoch reader after the reported full-suite timeout. Its child-file and parent-directory `Close()` failures are now joined into the returned error, but the calls remain synchronous; error propagation cannot resolve a `CloseHandle` that itself blocks. Keep the isolated `TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root` probe as a required diagnostic, and do not claim the timeout is fixed without its Windows Bash result.
- [x] Reinspect the Linux root-relative Recovery Lease Marker publisher: the temp file is synced and explicitly closed before no-replace `linkat`; deferred cleanup closes the temp file on early exits and joins close errors, then closes the pinned directory. Existing publication ordering and owner-preservation behavior remain unchanged.
- [x] Confirm the marker publisher's existing regression coverage remains consolidated in `host_argument_test.go`; no per-case test file was added.
- [ ] Obtain the isolated Windows Recovery Epoch close-stage result, then rerun the named reopen/retry regression and full Go 1.26.5 suite with an outer Bash timeout longer than the Go test timeout. The stale-owner pair passing does not cover this close-stage failure.
- [ ] Run the Linux/portable Unix reader and marker regressions plus the seven-target Unix cross-build matrix; source inspection is not a substitute for execution.
- Validation: remote source review only. No Bash test, cross-build, or local worktree inspection was available in this assistant environment; no test is marked passed from this review. CI/Actions remain intentionally excluded.


## 2026-12-28 — Reconcile reported receipt retry test with remote main

- [x] Recheck the latest remote `main` ref (`3210aa32a09572e945b0ad39fdb40dc41e3f126c`) before further edits; repository default branch and active branch remain `main`.
- [x] Inspect the complete remote `host_argument_test.go` and receipt-store implementation around directory-sync retry. Remote main contains `TestFileMutationReceiptStoreReopenResyncsPublishedReceiptAfterDirectorySyncFailure` and the idempotent `Save` path calls `syncRoot()` when the already-published receipt exactly matches.
- [x] The user-reported test name `TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion` is not present in the current remote main test source. Do not infer that the local failure has been fixed or that the test is obsolete: the earlier timed-out pull left the user's actual local branch/worktree status unverified, and the reported test may exist in local-only changes or a different checkout state.
- [ ] Before changing the receipt retry implementation or synchronizing code, obtain the user's current Bash `git status --short --branch`, `git rev-parse HEAD`, and the exact test source/result. Preserve any local modifications; do not reset, clean, or overwrite them.
- [ ] Once local/remote provenance is reconciled, inspect whether the reported recovery-lease-fenced retry path uses the same receipt store instance, a reopened store, or a different wrapper; verify the journal remains contiguous and exactly one version is published after sync retry.
- Validation: remote source inspection only. No Bash test was executed and no runtime result is inferred. CI/Actions remain excluded.


## 2026-12-28 — Correct receipt retry test inventory and narrow Windows close diagnosis

- [x] Correct the previous iteration's test-inventory statement: the current remote `main` does contain `TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion` in `host_argument_test.go` (around line 17603). The earlier claim that this test was absent was an inspection error; do not use that claim to explain the user's timeout.
- [x] Re-read the complete regression. It publishes Applying, injects a post-publication directory-sync failure for Applied, verifies the frame through a newly opened store, retries through the reopened store under the same live lease, and asserts the journal versions are exactly `[1 2]` plus a final successful reopen/load.
- [x] Re-read the Windows epoch reader and the Windows pinned-directory stage probe. The reader opens the pinned root, opens the child relative to it, reads at most nine bytes, then closes the child and parent via deferred `os.File.Close`; close errors are joined, but a synchronous close that does not return remains outside error handling.
- [x] The existing Windows probe separates idle directory close, child-read then child/parent close, production epoch-reader close path, and child-delete then parent close. Its logs can identify the last completed stage when run with `-v`.
- [ ] Obtain the exact Windows Bash output for `go test . -run '^TestWindowsPinnedDirectoryCloseStages$' -count=1 -v -timeout=60s`. Do not alter handle flags, close order, or replace the pinned-root reader speculatively before this stage evidence is available.
- [ ] Then rerun `go test . -run '^TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion$' -count=1 -v -timeout=120s`, followed by the full package suite with an outer Bash timeout longer than the Go timeout.
- Validation: remote source inspection only; no Bash tests or cross-builds executed. CI/Actions remain excluded.


## 2026-12-28 — Add stage-level callbacks to the Windows Recovery Epoch close probe

- [x] Keep the public/internal production entry point `readRecoveryEpochFileAtRecoveryRoot` behavior unchanged: it delegates to a private helper with both close callbacks bound to `os.File.Close`.
- [x] Extract the existing reader body into `readRecoveryEpochFileAtRecoveryRootWithClose`. It rejects missing close callbacks, preserves pinned-directory and relative-child opens, preserves the 9-byte read limit, joins close errors, and retains LIFO close order (child file first, parent directory second).
- [x] Upgrade the Windows `read-recovery-epoch-through-pinned-root` probe to log immediately before and after each real production close callback. The final log now distinguishes a child-handle close stall from a parent-directory close stall.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages$' -count=1 -v -timeout=60s` on the affected Windows Git Bash host and capture the last stage log.
- [ ] Run the focused receipt retry regression and then the full Go test suite after the Windows probe result is known.
- Validation: inspected the exact GitHub commit diffs and verified only the intended reader and Windows test files changed in these two code commits. No local Bash execution or Windows runtime validation is available in this session; do not mark the new probe as passed. CI/Actions remain excluded.


## 2026-12-28 — Verify Windows Recovery Epoch close-error aggregation

- [x] Add `TestWindowsRecoveryEpochReaderCloseErrors` alongside the existing Windows platform tests. It exercises the extracted reader with real file/directory handles and injected close errors, asserts both errors remain discoverable through `errors.Is`, and verifies strict child-before-parent close order.
- [x] Verify that the helper rejects a missing close callback before opening handles.
- [x] Correct import ordering and keep the stage-probe documentation attached to `TestWindowsPinnedDirectoryCloseStages` rather than the new test.
- [ ] Run `go test . -run '^(TestWindowsRecoveryEpochReaderCloseErrors|TestWindowsPinnedDirectoryCloseStages)$' -count=1 -v -timeout=90s` on Windows Git Bash. Then rerun the focused receipt retry regression and full package suite.
- Validation: reviewed the GitHub diffs for the test addition and tidy-up; no local Bash, gofmt, Windows runtime, or cross-build execution was available. Do not treat source inspection as a passing test. CI/Actions remain excluded.


## 2026-12-28 — Complete symmetric close-callback validation and retry local checkout

- [x] Extend `TestWindowsRecoveryEpochReaderCloseErrors` to reject both missing close callbacks (file and directory), covering the symmetric guard paths.
- [x] Verify the new test-only commit changes only `host_argument_platform_windows_test.go`.
- [ ] Execute the Windows close-stage and close-error tests on the affected Windows Git Bash host; the result is still required before changing native handle flags or close behavior.
- [ ] Rerun the focused receipt retry test and full Go suite after Windows diagnosis.
- Validation attempt: the available Linux shell reports Go 1.23.2, but an isolated shallow clone failed because this execution environment cannot resolve `github.com`. No local repository checkout was created, no Go tests were run, and no local user worktree was touched. GitHub remote inspection confirms `main` at `dacbdafabdae93e6d570294111e59e574377218c`. CI/Actions remain excluded.


## 2026-12-28 — Cover Windows Recovery Epoch child-open failure cleanup

- [x] Extend `TestWindowsRecoveryEpochReaderCloseErrors` with a missing-child case. The Windows NTSTATUS translation maps object-name/path-not-found to `os.ErrNotExist`, so the test asserts the original open failure and injected parent-directory close failure are both preserved via `errors.Is`.
- [x] Assert the file close callback is not invoked when the child handle was never opened, while the parent directory close callback still runs exactly once.
- [x] Review `windowsTransactionStoreNTStatusError` and the relative `NtCreateFile` error path to ground the not-exist assertion in the implementation.
- [ ] Run `go test . -run '^TestWindowsRecoveryEpochReaderCloseErrors$' -count=1 -v -timeout=60s` on Windows, then the pinned-directory stage probe, receipt retry regression, and full suite.
- Validation: remote diff/source inspection only. No local test or gofmt execution is available in this session; this test remains unverified until run on Windows. CI/Actions remain excluded.

## 2026-12-28 — Resume iteration and reconcile remote main with available Bash environment

- [x] Recheck the remote branch search for the repository: the matching development branch is `main`; no branch was created, switched, or modified during this inspection.
- [x] Recheck recent commits. Remote `main` is at `30113a453c6169d5fc0954dd79fb3bf8e72bcbcd` (`docs: record Windows epoch open cleanup coverage`), following the Windows Recovery Epoch child-open cleanup regression commit `edc98e634790604f9a9af9b45d6c86c1dbaef166`.
- [x] Re-read the active task ledger and the latest implementation notes. P001 remains the highest-priority active task; P002/P003/P004 remain implemented but not runtime-accepted.
- [x] Reinspect the Unix Recovery Epoch reader and its consolidated test file. Confirmed pinned-root identity validation, descriptor-relative `Openat`, `O_NOFOLLOW|O_NONBLOCK`, regular-file validation, a nine-byte read cap, and FIFO/symlink/boundary regression cases. This is source review, not execution evidence.
- [x] Reinspect the Unix Recovery Lease Marker removal path. Confirmed descriptor-relative opens and `Unlinkat`, plus the documented final same-name replacement window between identity recheck and unlink.
- [x] Reinspect the Windows Recovery Epoch reader and its close-error helper. Confirmed child-before-parent close order, joined close errors, callback validation, and the missing-child cleanup regression in the latest commit.
- [ ] Obtain the user's actual local `git status --short --branch` and `git rev-parse HEAD` after the earlier timed-out pull. The available execution container is at `/`, has no checkout of this repository, and therefore cannot establish the user's local worktree state.
- [ ] Run project tests and cross-builds under Go 1.26. The available Bash environment reports `go1.23.2 linux/amd64`, while `go.mod` requires Go 1.26; do not run or report project tests as valid under this incompatible toolchain.
- [ ] Continue P001 by reconciling the user's Go 1.26.5 Windows Git Bash checkout and collecting the exact targeted test output for the Windows close-stage probe, close-error regression, receipt retry regression, and full suite. Then continue the independent Unix runtime/cross-build acceptance for P002/P003/P004.
- Validation: Bash environment inspection confirmed no repository checkout and Go 1.23.2. Remote GitHub source/commit inspection only; no project test, gofmt, or cross-build was executed. No production source change is claimed. CI/Actions were not inspected.


## 2026-12-28 — Reject non-regular Unix recovery markers before reading

- [x] Reinspect the Unix direct marker reader, pinned-root marker reader, and pinned-root removal path after reviewing their special-file protections.
- [x] Found a validation-order defect: each path opened with `O_NONBLOCK` but performed a bounded read before checking the opened descriptor's file type. Although this prevents the usual FIFO open hang, it can still issue a read against a non-regular device before rejecting it.
- [x] Reorder all three paths to stat and validate the opened descriptor as a regular file (and, where applicable, the expected inode) before reading any bytes.
- [x] Preserve explicit file-close error propagation on every early return, including descriptor-stat failure and non-regular/replaced entries; use `errors.Join` so a nil close error is not formatted as a spurious wrapped error.
- [x] Reuse the existing Unix marker tests for regular files, symlinks, FIFOs, size bounds, and removal identity checks; no test file was added.
- [ ] Run the direct marker reader, root-relative marker reader, removal, and publication regressions on Go 1.26.5 for the affected Unix targets; then run the Unix cross-build matrix and the Windows suite.
- Validation: source-only change review. No local checkout is available and the current Bash environment has Go 1.23.2, so no project tests, gofmt, or cross-build were executed. Do not mark P004 complete until runtime acceptance succeeds. CI/Actions were not inspected.


## 2026-12-28 — Reject Linux recovery FIFO before quarantine read

- [x] Reinspect the Linux-specific `removeRecoveryEntryAtRoot` implementation, distinct from the portable Unix implementation updated in the previous iteration.
- [x] Found the same validation-order issue in the Linux quarantine path: it called `io.ReadAll` immediately after `file.Stat`, and only afterward checked `Mode().IsRegular()`. The descriptor was opened with `O_NONBLOCK`, so FIFO open was nonblocking, but a read was still attempted before rejecting the special file.
- [x] Move the regular-file check directly after descriptor stat and before any content read. Reject non-regular entries without reading, while closing both the child file and pinned directory and preserving both close errors with `errors.Join`.
- [x] Keep the existing Linux stale-marker FIFO regression in `host_argument_platform_linux_test.go`; it already verifies that stale cleanup rejects and preserves a FIFO entry. No new test file was created.
- [ ] Run the Linux stale-marker FIFO, same-content replacement/quarantine, and marker reader regressions on Go 1.26.5, then the full suite and Unix cross-build matrix.
- Validation: source review and GitHub commit only. No local repository checkout is available in this Bash environment; Go 1.23.2 does not satisfy the repository's Go 1.26 requirement. No tests, gofmt, or cross-builds were executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve close failures in the portable receipt journal reader

- [x] Reinspect Linux, Unix, and fallback receipt journal readers alongside their existing tests.
- [x] Confirm Linux and supported Unix readers already use named return errors and join deferred file-close failures into the returned error.
- [x] Found that the portable fallback reader (build constraint !linux && !aix && !darwin && !dragonfly && !freebsd && !netbsd && !openbsd && !solaris) used a bare defer file.Close(), silently discarding close failures on successful reads and on earlier error returns.
- [x] Change the fallback reader to named return values and join a contextual close error using errors.Join, preserving the primary read/stat/identity error while making close failures observable.
- [x] Keep the existing portable regular-file and directory-rejection tests in the current test file; no test-file fragmentation.
- [ ] Run portable reader tests on Go 1.26.5 for Windows and at least one other fallback target, then run the receipt journal regression group and full suite.
- Validation: source inspection and remote commit only. No local project checkout is available in this Bash environment; installed Go is 1.23.2 while the module requires Go 1.26. No tests, gofmt, or cross-builds were executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve portable recovery epoch reader close failures

- [x] Extend the cross-platform close-error audit from receipt journals to the shared recovery epoch counter reader.
- [x] Found the non-Linux recovery epoch reader used a bare defer file.Close(), discarding close failures after a successful read and when an earlier validation/read error was returned.
- [x] Use named return values and errors.Join with a contextual close error, preserving the primary operation error.
- [x] Keep existing recovery epoch reader tests and platform-specific tests; no test-file fragmentation.
- [ ] Run recovery epoch reader regressions on Go 1.26.5 across Linux, Windows, and a supported Unix target; run relevant receipt/recovery tests and full suite.
- Validation: source inspection and remote commit only. No local project checkout is available in this Bash environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. No tests, gofmt, or cross-builds were executed. CI/Actions were not inspected.


## 2026-12-28 — Validate fallback recovery epoch entry names

- [x] Compare recovery epoch entry-name validation across Linux, Windows, supported Unix, and portable fallback readers.
- [x] Found the fallback reader joined the caller-supplied name to the root without applying the shared single-entry-name validator used by the other platform implementations. A traversal or absolute path could therefore escape the intended recovery root.
- [x] Apply validateHostArgumentTransactionStoreEntryName before root validation and pathname construction.
- [x] Add fallback-build-tagged regression coverage for empty, dot, dot-dot, parent traversal, absolute path, and valid regular-file reads.
- [ ] Run the fallback reader tests on Go 1.26.5 for an applicable fallback target, plus Linux/Windows/Unix recovery epoch suites and full tests.
- Validation: source inspection and remote commits only. No local project checkout is available in this Bash environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. Tests, gofmt, and cross-builds were not executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve fallback transaction-store reader close failures

- [x] Audit the compatibility transaction-store reader after the receipt journal and recovery epoch close-error fixes.
- [x] Found both the opened entry handle and pinned directory handle were closed with bare deferred Close calls, discarding close failures on success and on early error returns.
- [x] Convert the limited reader to named returns and join contextual file-close and directory-close errors; defer order preserves entry-before-directory close.
- [x] Add fallback-build-tagged tests for regular-file reads, invalid/escaping names, and directory rejection.
- [ ] Run fallback reader tests on a supported fallback target with Go 1.26.5; run reader regressions for Linux, Windows, Unix, and full suite.
- Validation: remote source review and commits only. No local checkout is available in this environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. No tests, gofmt, or cross-builds were executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve portable transaction-store directory close failures

- [x] Audit non-Linux/non-Windows transaction-store directory lifecycle across open, enumeration, portable publication, and directory-sync preparation.
- [x] Found identity-check error paths and the enumeration/publication/sync helpers discarded directory-handle Close failures.
- [x] Join close errors with the primary identity/stat/read errors; make publication and sync preparation abort if the validated directory handle cannot be closed cleanly.
- [x] Keep the documented pathname check-to-use limitation unchanged; this change improves error observability and does not claim to remove portable races.
- [ ] Run applicable Unix and fallback-target directory/store tests on Go 1.26.5, followed by the full suite.
- Validation: remote source review and commit only. No local project checkout is available in this environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. Tests, gofmt, and cross-builds were not executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve fallback recovery epoch temp cleanup failures

- [x] Audit portable Recovery Epoch publication and failure cleanup.
- [x] Found the fallback cleanup closure discarded temporary-file Close and Remove errors on chmod/write/sync failures; rename failure also discarded removal errors.
- [x] Track close/publication state and join contextual close/removal failures into the named return error without double-closing an already-closed handle.
- [x] Preserve the published epoch when directory sync fails, report the sync failure explicitly, and avoid treating a post-rename file as an unpublished temp.
- [x] Add fallback-build-tagged regression coverage injecting directory-sync failure and checking the published epoch bytes and absence of leftover temp files.
- [ ] Run applicable Unix and fallback-target Recovery Epoch writer/reader suites on Go 1.26.5, then the full suite.
- Validation: remote source review and commits only. No local project checkout is available in this environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. Tests, gofmt, and cross-builds were not executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve recovery gate acquisition close failures

- [x] Verify the Recovery Epoch increment call site: `Acquire` holds the per-operation cross-process recovery gate from before the current-owner check through epoch allocation and marker publication, so concurrent acquisitions for the same operation are serialized; the writer is not independently callable as a lease-store transaction.
- [x] Audit recovery-gate acquisition failure paths and found opened gate handles were closed with ignored errors after context cancellation, lock failure, and identity validation failure.
- [x] Join contextual gate-file close failures with the primary acquisition error on every post-open failure path, including cancellation while waiting for the OS lock.
- [x] Re-fetch and inspect the modified acquisition function; no ignored `_ = file.Close()` remains in that function.
- [ ] Run recovery lease/gate regression tests and the full suite on Go 1.26.5. Fault-injected close-error coverage remains desirable if a deterministic close seam can be added without broadening production API surface.
- Validation: remote source review and commits only. No local project checkout is available in this environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. Tests, gofmt, and cross-builds were not executed. CI/Actions were not inspected.

## 2026-12-28 — Verify real Receipt Store lease takeover fencing

- [x] Inspect the existing `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` coverage in `host_argument_test.go`: it exercises a real file-backed recovery lease store and receipt store, not only an in-memory guard.
- [x] Record user-reported Go 1.26.5 Windows result: `go test . -run '^TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover$' -count=1 -v -timeout=60s` passed (exit 0).
- [x] Confirm the test asserts epoch-1 predecessor Save rejection after epoch-2 takeover; epoch-2 successor handoff and terminal receipt persistence across store reopen; predecessor Release rejection with the precise stale-epoch error; byte-for-byte preservation of the successor's durable marker; and successful active validation of the successor lease.
- [ ] Continue the broader P001/P002/P003/P004 acceptance gates: inspect the user's local branch/worktree; run the complete Go 1.26.5 suite; execute applicable Unix runtime regressions and the supported Unix cross-build matrix. This isolated Windows regression does not satisfy those gates.
- Validation: user-reported targeted Windows test only; no local test command was run in the assistant environment. CI/Actions were not inspected.

## 2026-12-28 — Extend Unix recovery marker removal race coverage

- [x] Record the user-reported Go 1.26.5 Windows atomic-host-boundary regression result: `go test . -run '^TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary$' -count=1 -v -timeout=60s` passed (exit 0). This is a repeat targeted confirmation, not a full-suite result.
- [x] Review the Unix descriptor-relative marker removal path: it pins the root directory, uses `openat(O_NOFOLLOW|O_NONBLOCK)`, validates the opened entry identity and bytes, then performs a second identity check before `unlinkat`.
- [x] Add Unix build-tagged regression tests that replace a regular marker with a symlink or FIFO after the initial `Lstat`; assert removal rejects both substitutions, preserves the symlink target/FIFO entry, and does not block on FIFO open.
- [ ] Run the two new Unix marker-removal race tests on a supported Unix Go 1.26.5 runtime, then run the complete marker removal/read/publish suites and supported Unix cross-build matrix.
- [ ] Keep the residual final identity-check-to-`unlinkat` pathname race explicitly open: POSIX `unlinkat` cannot conditionally unlink only a previously verified inode. Do not claim the second check makes this last interval atomic; assess a platform-specific safe strategy separately before changing production semantics.
- Validation: new test source was committed after remote source review, but was not executed in this environment. The reported Windows atomic-host-boundary test is user-provided and does not execute these Unix-only tests. No local checkout/Go 1.26.5 toolchain is available here. CI/Actions were not inspected.

## 2026-12-28 — Validate stale recovery lease audit schema

- [x] Record user-reported Go 1.26.5 targeted result: `go test . -run '^TestStaleRecoveryLeaseAuditDecoderRejectsAmbiguousJSON$' -count=1 -v -timeout=60s` passed (exit 0).
- [x] Review the strict decoder: it already rejects duplicate/case-insensitive duplicate keys, unknown fields, and trailing JSON, but previously accepted unsupported schema versions and structurally valid records with missing identity, digest, verification, or timestamp values.
- [x] Harden decoding to require schema version 1, nonblank domain/operation/fingerprint/verification, an exact canonical lowercase 32-byte SHA-256 digest, and a canonical UTC RFC3339Nano timestamp. Keep duplicate-key and unknown-field rejection unchanged.
- [x] Extend the existing decoder regression test with unsupported version, missing/blank verification, malformed and uppercase digest, invalid timestamp, and noncanonical UTC-offset timestamp cases. The valid fixture now uses a real 64-character lowercase digest.
- [ ] Run the expanded decoder test and stale-cleanup/release integration regressions on Go 1.26.5, then the complete suite. The user-reported pass predates these new semantic assertions and does not validate this latest edit.
- Validation: source and test changes reviewed through the GitHub repository API and committed to `main`; no local Go test was executed in this environment. CI/Actions were not inspected.

## 2026-12-28 — Extend stale recovery audit semantic boundary tests

- [x] Record user-reported Go 1.26.5 integration results: `TestRecoveryLeaseReleaseRejectsTamperedStaleCleanupAudit`, `TestVerifiedStaleLeaseCleanupWaitsForInFlightReceiptPublication`, and `TestMutationBatchRecoveryLeaseReleaseRejectsUnexpectedMissingMarker` all passed (exit 0). These are targeted integration regressions, not a full-suite result.
- [x] Tighten audit timestamp validation to reject the zero `time.Time` value in addition to malformed and noncanonical UTC RFC3339Nano encodings.
- [x] Extend the existing decoder test with missing domain, operation ID, fingerprint, and zero-timestamp cases. Preserve the existing valid audit fixture and malformed-input cases.
- [ ] Run the expanded decoder test together with the three stale-cleanup/Release integration regressions on Go 1.26.5; the reported integration pass occurred before this latest zero-timestamp change and does not verify the newly added cases.
- [ ] Continue P001/P002/P003/P004 platform and full-suite acceptance gates; no Unix runtime or cross-build acceptance is implied by these Windows-targeted test results.
- Validation: production and test changes were reviewed remotely and committed to `main`; no local tests were executed in this environment. CI/Actions were not inspected.

## 2026-12-28 — Preserve combined receipt publication failures

- [x] Record user-reported Go 1.26.5 result: `TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError` passed (exit 0). This is a targeted test, not full-suite acceptance.
- [x] Extend the existing publisher-error regression to inject a publisher failure and a recovery-gate close failure in the same call; assert `errors.Is` can identify both causes and that the publisher ran exactly once for that invocation.
- [x] Reset the injected gate closer before deferred lease release so the test isolates the combined-error contract without contaminating cleanup.
- [ ] Run `TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError` and `TestRecoveryLeaseGateCloseErrorsPropagateFromValidationAndReceiptPublication` on Go 1.26.5. The reported pass predates this combined-failure assertion.
- Validation: test source reviewed and committed to `main`; no local Go test was executed in this environment. CI/Actions were not inspected.

## 2026-12-28 — Verify recovery marker removal content binding

- [x] Record user-reported Go 1.26.5 result: `TestRecoveryLeaseMarkerRootRemovalRejectsReplacedContents` passed (exit 0). The regression confirms removal refuses a pathname whose current bytes differ from the caller's expected marker bytes and preserves the replacement contents.
- [x] Review the platform implementations: Unix descriptor-relative removal and the portable pathname fallback both compare the opened regular file's bytes with `expectedData` and recheck file identity before unlink/removal.
- [ ] Retain the documented residual check-to-unlink race: portable fallback has a pathname check-to-`os.Remove` window; Unix `unlinkat` is relative to the pinned directory but cannot atomically condition unlink on the previously verified inode. Do not claim either path eliminates hostile concurrent replacement.
- [ ] Run the combined receipt publisher/gate-close error regression added in the preceding iteration; the most recent user result covers marker removal, not that receipt test.
- Validation: implementation and test source reviewed remotely; the marker-removal test pass is user-reported. No local tests were executed in this environment. CI/Actions were not inspected.

## 2026-12-28 — Exercise FIFO rejection through the pinned-root marker reader

- [x] Record user-reported Go 1.26.5 result: `TestRecoveryLeaseMarkerRootReadAndRemove` passed (exit 0), covering the root-relative marker read/remove happy path.
- [x] Extend the Linux-specific marker reader tests with `TestRecoveryLeaseMarkerRootReadRejectsFIFOWithoutBlocking`. Exercise `readRecoveryLeaseMarkerAtRoot` itself (not only the standalone pathname reader), assert prompt rejection, and verify the FIFO remains untouched.
- [ ] Run the new root-reader FIFO test together with `TestRecoveryLeaseMarkerRootReadAndRemove`, `TestRecoveryLeaseMarkerRootRejectsSymlinkAndReplacement`, and the standalone FIFO reader regression on Go 1.26.5.
- [ ] Continue platform-specific review: Linux uses descriptor-relative `openat`; BSD/macOS-family Unix and Windows have separate root-relative implementations. This Linux test does not establish runtime acceptance on those targets.
- Validation: test change committed to `main` and source/imports reviewed remotely; no local Go tests were executed in this environment. CI/Actions were not inspected.

## 2026-12-28 — Reject receipt-store root symlink substitution

- [x] Record user-reported Go 1.26.5 results: ordered mutation-batch reconciliation and per-receipt persistence; directory-sync capability/platform agreement; removed-root reporting; backing-path replacement by a regular file; and backing-directory replacement by another directory all passed (exit 0).
- [x] Change receipt-store `validateRoot` from `os.Stat` to `os.Lstat`. The store canonicalizes its root when opened, so a later symlink/reparse-point substitution must be rejected even when following that link would reach the original directory inode.
- [x] Add `TestFileMutationReceiptStoreRejectsBackingPathReplacedBySymlink`: rename the original root, substitute a directory symlink at the original pathname, require both Load and Save to report `ErrHostArgumentTransactionStoreRootReplaced`, and verify the original directory remains untouched. The test skips where directory symlink creation is unavailable.
- [ ] Run the five user-reported receipt-store tests plus `TestFileMutationReceiptStoreRejectsBackingPathReplacedBySymlink` on Go 1.26.5; the five reported passes predate this change and do not validate the new regression.
- Validation: production and test changes committed to `main` and remotely re-fetched for source verification; no local Go tests were executed in this environment. CI/Actions were not inspected.

## 2026-12-28 — Verify Windows pinned-directory close stages and root reparse rejection

- [x] Record user-reported Go 1.26.5 Windows result: `TestWindowsPinnedDirectoryCloseStages` passed (exit 0), covering idle parent-handle close, child-read then parent close, recovery-epoch reader child/parent close, and DELETE-child then parent close.
- [x] Review the Windows directory-handle path: `openHostArgumentTransactionStoreDirectoryPlatform` opens with `FILE_FLAG_OPEN_REPARSE_POINT` semantics, validates directory identity (including creation time), and rejects reparse-point roots using handle metadata.
- [x] Add `TestWindowsPinnedDirectoryRejectsRootReparsePoint` to the existing Windows platform test file. It creates a directory symlink at the root pathname, requires the pinned-directory opener to reject it, and verifies the target sentinel remains unchanged. The test skips when Windows symlink privileges/Developer Mode are unavailable.
- [ ] Run `TestWindowsPinnedDirectoryRejectsRootReparsePoint` on Go 1.26.5 Windows; the reported close-stage pass predates this new regression and does not validate it.
- [ ] Run the receipt-store root symlink substitution regression on Windows as well; it exercises the generic `Lstat` validation path.
- Validation: Windows production code and test source reviewed remotely; new test committed to `main`. No local Windows test was executed in this environment. CI/Actions were not inspected.
 -count=1 -v -timeout=60s` passed (exit 0); the Recovery Epoch child-read/parent-close stage is now runtime-verified.
- [x] Harden the Windows Recovery Epoch reader's close-error handling: both child-file and parent-directory `Close()` failures are now joined into the returned error, matching adjacent pinned-root readers; close order remains child before parent.
- [x] Harden the Unix Recovery Epoch reader and portable Unix Receipt Journal reader to join child-file close failures into their returned errors; the Unix Epoch reader also reports pinned-root directory close failures. Child-before-parent close ordering and bounded reads are preserved.
- [x] Extend close-error propagation to the Unix transaction-store reader (child file and pinned directory), Recovery Lease Marker root reader (pinned directory), and descriptor-relative marker publisher (pinned directory).

## Active task ledger

| ID | Priority | Module | Status | Progress |
|---|---|---|---|---:|
| P001 | P1 | Local toolchain / Git validation | 部分解除阻塞 | 40% |
| P002 | P1 | Receipt Journal readers | 进行中 | 80% |
| P003 | P1 | Recovery Epoch reader | 进行中 | 80% |
| P004 | P1 | Recovery Lease Marker publish/read/removal | 进行中 | 91% |

- **P001 — Restore a verifiable local Go 1.26 Bash environment.** Goal: inspect the post-timeout local branch/worktree without overwriting user changes and execute project validation. Acceptance: local branch is confirmed as `main`; worktree ownership is understood; Go 1.26.5 is available; relevant tests and builds report real Bash exit codes. Go 1.26.5 is confirmed on the user's Windows host, but the local branch/worktree and full-suite result remain unreported. The assistant execution container is not a repository checkout and has Go 1.23.2 only.
- **P002 — Harden Receipt Journal reads on Unix.** Goal: reject symlink/special-file substitution without blocking while retaining bounded frame validation. Acceptance: Linux and portable Unix regular-file, symlink, FIFO, frame-boundary and corruption tests pass; Unix cross-builds pass. Implementation and regression tests are present; runtime validation remains outstanding.
- **P003 — Harden Recovery Epoch reads on Unix.** Goal: open the epoch entry relative to a verified directory descriptor, reject final-component symlinks and special files without blocking, and retain the nine-byte corruption-detection bound. Acceptance: regular-file, symlink, FIFO, nine-byte-bound and epoch high-water tests pass on supported Unix targets; cross-builds pass. Implementation and targeted regression tests are present; runtime validation remains outstanding.
- **P004 — Harden Recovery Lease Marker publication, reads, and removal on Unix.** Audit JSON is now decoded fail-closed: duplicate keys (including case-folded aliases), unknown fields, and trailing JSON are rejected; dedicated parser regressions added. Runtime acceptance remains outstanding. Goal: reject symlink and special-file substitution without blocking, retain the 64 KiB size cap, use pinned-root operations where the target API supports them, and preserve no-replace publication semantics. Acceptance: direct/root-relative publish, read, and removal tests cover regular files, symlinks, FIFOs, size bounds, same-content entry replacement, root replacement, and existing-final-name collisions; full Windows suite and Unix cross-builds pass. Darwin, DragonFly, FreeBSD, NetBSD, and OpenBSD use descriptor-relative `Linkat` publication. AIX and Solaris do not expose `Linkat` in `x/sys/unix v0.28.0`, so their publication remains on the existing path-based no-replace fallback; this is an explicit platform security limitation, not equivalent root-replacement protection. Unix removal still has a final same-name race between identity recheck and `unlinkat`; runtime validation remains outstanding.

Progress snapshot: 4 active tasks; 0 completed, 4 in progress; mean task progress 72.5%; most recent implementation iteration 2026-12-28. Progress is implementation-stage only; no task is marked complete until runtime acceptance tests pass.

## 2026-12-28 — Reconcile stale lease Release assertion with fencing contract

- [x] Record user-reported `go test ./... -json -timeout=300s` result: exit 1 after the 5-minute package timeout. `TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary` expected `owner1.Release()` to succeed after epoch 2 had superseded epoch 1, but production correctly returned `ErrHostArgumentTransactionMutationReceiptStaleEpoch`.
- [x] Cross-check `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover`, which already requires the predecessor's `Release()` to return the same stale-epoch error while preserving the successor marker. Updated the earlier atomic-host-boundary test to assert the same contract; no production fencing behavior was weakened.
- [x] User-reported Windows Go 1.26.5 Bash result: `go test . -run '^TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary$' -count=1 -v -timeout=60s` passed (exit 0).
- [ ] Re-run the full package suite with a test timeout comfortably above 5 minutes and an outer command timeout that also exceeds it. The user's command wrapper previously reported its own timeout at 5m15s, so a longer Go `-timeout` alone will not help unless the outer execution limit is raised too.
- [x] Review the Windows recovery-gate open path and the existing cancellation regressions. The production opener performs synchronous `NtCreateFile` before the caller's post-open context check; the cancellation-during-open test exercises a deliberately blocked injected opener, not a blocked native filesystem syscall. The reported stack identifies the syscall active at the package alarm, but because the test had just started (`0s`) it does not prove the native open itself hung. Do not alter gate semantics until the second test is run alone with a dedicated timeout and its own elapsed-time/stack evidence.
- Validation: test assertion change committed as `6670fe9`; no test execution occurred in the assistant environment.

## 2026-12-28 — Make Recovery Lease Marker publication platform-API aware

- [x] Audit the complete marker lifecycle after the read/remove hardening. Publication still used `publishRecoveryLeaseMarkerAtRootWithOps` with joined pathnames on every non-Linux/non-Windows Unix target, so the root could be replaced between validation and link creation.
- [x] Add a descriptor-relative Unix publisher for Darwin, DragonFly, FreeBSD, NetBSD, and OpenBSD. It opens and verifies the root directory, creates the private temp entry with `openat(O_CREAT|O_EXCL|O_NOFOLLOW)`, writes and syncs the inode, publishes with no-replace `Linkat`, unlinks the private name relative to the same directory descriptor, and syncs the directory when the platform reports support.
- [x] Narrow the `Linkat` implementation build constraint to the five targets that actually expose `unix.Linkat` in `golang.org/x/sys v0.28.0`.
- [x] Add an AIX/Solaris-specific publisher that retains the existing no-replace path-based fallback. Source inspection found `Openat` and `Unlinkat` declarations but no `Linkat` wrapper for AIX or Solaris in this dependency version; do not make unsupported API calls or claim equivalent root-path race protection on these two targets.
- [x] Add regression tests for successful publication, temp-name cleanup, existing final-name no-replace behavior, and rejection of a replaced root identity.
- [ ] Execute the marker publish/read/remove regressions, full Windows suite, and the seven-target Unix cross-build matrix under Go 1.26.5. The user's last reported command only confirmed `go version`; no project test result has been supplied for these commits.
- Security boundary: descriptor-relative publication is implemented only where `Linkat` is available. AIX/Solaris retain a documented pathname fallback. Descriptor-relative removal still has a final same-name replacement window before `unlinkat`. CI/Actions were not inspected.

## 2026-12-28 — Pin the Unix Recovery Lease Marker root during removals

- [x] Audit the removal path separately from the root-relative reader. The existing `removeRecoveryEntryAtRoot` lived in the generic `!linux && !windows` fallback and used joined pathnames plus `os.Remove`, so Unix root-path replacement could redirect the final unlink despite the newly pinned read path.
- [x] Narrow `host_argument_transaction_recovery_lease_marker_root_fallback.go` to non-Linux/non-Windows/non-listed-Unix targets.
- [x] Add `host_argument_transaction_recovery_lease_marker_remove_unix.go`. It opens and identity-checks the root directory, uses `openat` with `O_NOFOLLOW|O_NONBLOCK` to inspect the entry, verifies inode identity and exact bounded contents, revalidates the root pathname, reopens the entry relative to the pinned directory, and unlinks through `unlinkat`.
- [x] Add deterministic tests for a root replacement after the initial metadata check and a same-content entry replacement. The root replacement must not redirect deletion into the replacement directory; the same-content replacement must not be mistaken for the originally inspected inode.
- [x] Inspect `golang.org/x/sys v0.28.0` Unix syscall declarations: `Openat` and `Unlinkat` are declared for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris. This is source/API inspection only, not cross-compilation.
- [ ] Run the new removal regressions and the complete Unix reader/epoch/receipt test matrix with Go 1.26.5; run the full Windows suite and Unix cross-builds. No tests were executed by the assistant in this iteration.
- Security boundary: descriptor-relative `unlinkat` prevents root pathname replacement from redirecting the operation. A final same-name replacement can still race between the last identity check and `unlinkat`; this fallback therefore retains the trusted, owner-controlled recovery-directory assumption and does not claim an atomic inode-bound unlink. CI/Actions were not inspected.

## 2026-12-28 — Pin the Unix Recovery Lease Marker root during reads

- [x] Inspect the portable `readRecoveryLeaseMarkerAtRoot` path: it validated the root pathname and then reopened the marker by a joined pathname, leaving a root-directory replacement window between validation and entry open.
- [x] Remove the generic pathname-based root-read implementation from `host_argument_transaction_recovery_lease_marker_root_fallback.go` while retaining its portable removal fallback.
- [x] Add `host_argument_transaction_recovery_lease_marker_root_unix.go`: open the store directory, compare the opened directory identity to the expected root, then use `unix.Openat(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; reject non-regular files and retain the 64 KiB bound.
- [x] Preserve the pathname-based root-reader fallback for JS/WASI and other non-Linux/non-Windows/non-Unix targets in `host_argument_transaction_recovery_lease_marker_root_other.go`; the Unix split must not leave those build targets without an implementation.
- [x] Extend the existing Unix marker reader test file with root-relative regular-file, symlink, and FIFO cases; keep tests consolidated within the same module test file.
- [ ] Validate direct and root-relative marker tests on Go 1.26.5 for supported Unix targets and run the full Windows suite. No tests were executed by the assistant in this iteration.
- Verification boundary: implementation and regression tests are committed; compile/runtime success remains unverified. CI/Actions were not inspected.

## 2026-12-28 — Harden portable Unix Recovery Lease Marker reads

- [x] Record the user-reported toolchain: `go1.26.5 windows/amd64`. This confirms Go 1.26 is available on the user's Windows host; it does not establish that the full suite passed or that Unix cross-builds ran.
- [x] Inspect `host_argument_transaction_recovery_lease_marker_read_other.go`: its `Lstat` then `OpenFile` sequence lacked `O_NOFOLLOW` on Unix. A raced symlink could be followed; a raced FIFO was not covered by a portable Unix-specific regression.
- [x] Narrow the generic marker-reader build constraint so AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris select a dedicated Unix implementation while Windows retains the generic implementation.
- [x] Add `host_argument_transaction_recovery_lease_marker_read_unix.go`: preserve the invocation-scoped post-Lstat test hook and identity/size checks, but open with `unix.Open(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; inspect the opened descriptor and reject non-regular files before accepting up to 64 KiB.
- [x] Add `host_argument_transaction_recovery_lease_marker_read_unix_test.go` for exact/over-limit reads, symlink rejection, and FIFO nonblocking behavior.
- [ ] Run the Windows full suite under the user's Go 1.26.5 environment, then run Unix tests and the seven-target Unix cross-build matrix. No test command has been executed by the assistant in this iteration.
- Verification boundary: implementation and tests are committed; source inspection does not establish compilation or runtime success. CI/Actions were not inspected.

## 2026-12-28 — Fix duplicate portable receipt symlink test declaration

- [x] Record the user-reported `go test ./... -json -timeout=300s` compile failure: `TestPortableReceiptJournalReaderRejectsSymlink` was declared both in `host_argument_test.go` and `host_argument_transaction_mutation_receipt_read_other_test.go`; package compilation stopped before running tests (zero failing test cases).
- [x] Keep the existing cross-platform symlink regression in `host_argument_test.go` (it skips Linux, where the portable pathname reader is not used).
- [x] Remove only the duplicate declaration from `host_argument_transaction_mutation_receipt_read_other_test.go`; retain its regular-file and directory rejection coverage.
- [ ] Re-run `go test ./... -json -timeout=300s` under the project's Go 1.26 toolchain and inspect the full JSON output for subsequent compile/runtime failures. The fix is committed remotely, but no local Bash execution is available in this assistant container.
- Verification boundary: this resolves the specific duplicate symbol visible in the supplied compiler diagnostic by source inspection; it is not a test pass. CI/Actions were not inspected.

## 2026-12-28 — Harden portable Unix Recovery Epoch reads

- [x] Re-read the current portable epoch fallback and confirm it still performs pathname-based checks before a potentially blocking open; the fallback read cap is applied only after open succeeds.
- [x] Add `host_argument_transaction_mutation_batch_recovery_epoch_read_unix.go`: open the verified store directory, compare its descriptor identity with the expected root, then use `unix.Openat(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; reject non-regular descriptors before reading at most nine bytes.
- [x] Narrow `host_argument_transaction_mutation_batch_recovery_epoch_read_fallback.go` so the Unix implementation owns AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris targets while Linux and Windows keep their existing specialized implementations.
- [x] Add `host_argument_transaction_mutation_batch_recovery_epoch_read_unix_test.go` covering regular-file reads and the nine-byte bound, symlink rejection, and nonblocking FIFO rejection. The test uses the existing x/sys Unix dependency; no unrelated production abstraction was introduced.
- [ ] Run the new Unix epoch tests, receipt reader tests, epoch high-water/corruption tests, and Go 1.26 cross-builds on all affected targets. No Bash test command ran because this execution container has no checkout and only Go 1.23.2.
- Verification boundary: source edits were committed to `main`; implementation and tests have not been compiled or executed here. Do not report tests as passing. CI/Actions were not inspected.


## 2026-12-28 — Implement nonblocking Unix receipt journal open

- [x] Reconfirm `main` as the only branch used for this iteration. Existing non-main branches were left untouched.
- [x] Replace the Unix receipt-reader path's `Lstat` + blocking `os.Open` sequence with `unix.Open(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; inspect the opened descriptor and reject non-regular files before reading the bounded journal frame.
- [x] Scope the generic pathname reader to targets outside the Unix build-tag set, so Unix targets select the nonblocking implementation while Linux retains its existing specialized implementation.
- [x] Reuse the existing `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking` in `host_argument_transaction_mutation_receipt_read_other_unix_test.go`; no new test file was created.
- [ ] Run the FIFO regression, receipt frame/corruption tests, and cross-builds for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris using Go 1.26. The existing regression is present but has not been executed in this environment.
- [ ] Review whether the same portable fallback risk in Recovery Epoch warrants a corresponding capability split after receipt-reader validation.
- Verification boundary: source changes are committed; no Bash test, vet, or cross-build ran. Do not report the regression as passing. CI/Actions were not inspected.


## 2026-12-28 — Recheck remote main and strengthen stale-lease handoff evidence

- [x] Reconfirm the remote default branch is `main`; branch listing also shows an existing `test/gosub-three-level-loop-boundaries` branch. Leave it untouched; all ongoing work remains restricted to `main`. Latest reviewed code/test change remains `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`.
- [x] Inspect commit `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`: it strengthens `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` to require the precise `ErrHostArgumentTransactionMutationReceiptStaleEpoch` from the predecessor's `Release()`, and compares successor marker bytes before/after the stale release before validating the successor lease. This is test-only; no production behavior changed in that commit.
- [x] Re-read the updated integration test in `host_argument_test.go` and confirm its assertions cover durable receipt state/epoch, stale predecessor Save rejection, exact stale Release classification, byte-for-byte successor marker preservation, and successor lease validity.
- [ ] Execute `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` and adjacent lease lifecycle tests on Go 1.26 in the supported Bash environment. Source inspection is not a test pass.
- [ ] Keep the Go 1.26 environment gate open: this execution environment has Go 1.23.2, no repository checkout, and DNS resolution for `github.com` fails. A direct Bash `git ls-remote` attempt exited 128 with `Could not resolve host: github.com`; do not claim local Git status, tests, or commits.
- [ ] Resume with the active validation sequence above once a Go 1.26 checkout is available. Do not make production changes without a reproducible defect and runtime evidence.
- Verification boundary: no project test or vet command ran in this iteration. CI/Actions were not inspected.

---

## 2026-12-28 — Audit file-backed recovery lease release fencing

- [x] Recheck repository metadata: default branch is `main`; the remote branch listing contains `main` and an existing `test/gosub-three-level-loop-boundaries`. Do not create, switch to, modify, or delete the latter; this workflow remains on `main`.
- [x] Review `host_argument_transaction_mutation_batch_recovery_lease.go` acquisition and release paths. Acquisition checks for an existing marker before allocating a fencing epoch, allocates the epoch before marker publication, publishes with no-replace semantics, and syncs the directory before returning the lease.
- [x] Review `fileHostArgumentTransactionMutationBatchRecoveryLease.Release`: it serializes through the operation gate; distinguishes an unexpected missing marker from a same-call unlink awaiting directory-sync retry; validates a changed marker as a newer owner only when identity fields match and the successor epoch is greater; refuses to remove a changed marker; and marks the lease released only after directory sync succeeds.
- [x] Cross-check the existing takeover regression in `host_argument_test.go`: stale predecessor Release must return the stale-epoch sentinel, leave successor marker bytes unchanged, and leave the successor lease valid.
- [ ] Execute the takeover regression plus missing-marker, directory-sync retry, stale-cleanup audit, and concurrent Release lifecycle tests with Go 1.26. Static source review is not runtime verification.
- [ ] Environment gate remains open: this Bash environment has Go 1.23.2, no local checkout, and failed GitHub DNS resolution. No project test, vet, or build ran in this iteration.
- Review outcome: no reproducible production defect established; do not change lease implementation without runtime evidence. CI/Actions remain excluded.

---

## 2026-12-28 — Review fencing-epoch readers and platform implementations

- [x] Inspect the Linux epoch reader and writer in `host_argument_transaction_mutation_batch_recovery_epoch_read_linux.go` and `host_argument_transaction_mutation_batch_recovery_epoch_write_linux.go`. Directory-relative `openat` uses `O_NOFOLLOW|O_NONBLOCK`, verifies regular-file type before reading, and caps the counter read at nine bytes; publication stages and syncs the eight-byte counter before rename and directory sync.
- [x] Inspect Windows epoch reader: it opens relative to the verified store directory, rejects directory/reparse attributes and non-regular handles, and limits reads to nine bytes.
- [x] Identify an additional portable-fallback hardening target in `host_argument_transaction_mutation_batch_recovery_epoch_read_fallback.go` / `host_argument_transaction_mutation_batch_recovery_epoch_write_fallback.go`: the reader performs `Lstat` followed by blocking pathname `Open`, then `SameFile`; a hostile replacement with a FIFO between those calls can block before descriptor validation. The fallback does cap bytes after opening, but that does not prevent the open-time race.
- [ ] Add a deterministic, bounded regression for epoch-reader path replacement where supported, and evaluate a platform-safe nonblocking/no-follow fallback or explicitly document the residual race on platforms without such primitives. Do not claim the Lstat/Open check removes the race.
- [ ] Run epoch corruption, symlink, FIFO, and high-water persistence tests on native Go 1.26 targets, including the portable fallback target.
- Review outcome: Linux and Windows reader paths appear bounded and reject special files based on source inspection; portable fallback retains a check-to-open race. No production edit made because target-platform reproduction and validation are unavailable in this environment. CI/Actions remain excluded.

---

## 2026-12-28 — Tighten portable epoch-reader regression scope

- [x] Inspect the existing `TestRecoveryEpochReadUsesOpenedRootAndRejectsSymlink` and `TestRecoveryEpochReadRejectsReplacementRootIdentity` coverage in `host_argument_test.go`: they verify regular-file reads, symlink rejection, and replacement-root identity, but do not exercise FIFO/special-file substitution or the Lstat-to-open race.
- [x] Confirm the generic `readRecoveryEpochFile` implementation uses `os.Lstat`, then blocking `os.Open`, then descriptor `Stat`/`SameFile`, and only afterward performs a 9-byte bounded read. Therefore the size bound does not mitigate a FIFO blocking during `Open`.
- [x] Distinguish the platform paths: Linux and Windows route through their own descriptor-relative implementations; the `!linux && !windows` path delegates to the generic pathname reader. The concern is specifically the portable fallback and any other caller of the generic helper, not the Linux/Windows specialized reader.
- [ ] Add a fallback-target FIFO test that runs the reader in a subprocess with a hard timeout (avoid leaking a permanently blocked goroutine); include replacement-race coverage if a deterministic injection seam can be introduced without weakening production behavior.
- [ ] Decide per supported fallback OS whether a native nonblocking/no-follow implementation can be provided; otherwise document the residual race as a platform limitation rather than asserting that `Lstat`/`SameFile` closes it.
- Validation status: source inspection only; no Go 1.26 runtime tests or cross-builds executed in this environment. CI/Actions remain excluded.

---

## 2026-12-28 — Review portable WAL snapshot-open race coverage

- [x] Inspect the portable WAL fallback in `host_argument_transaction_registry_wal_fs_other.go`: `openHostArgumentTransactionWALSnapshotWithHook` performs `Lstat`, then blocking `os.Open`, then descriptor/path identity checks. As with the epoch fallback, the later `SameFile` checks cannot prevent a FIFO substituted between the first two operations from blocking in `Open`.
- [x] Inspect `host_argument_transaction_registry_wal_other_test.go`: deterministic regular-file replacement tests exist for WAL and snapshot opens, but no FIFO replacement test currently exercises the snapshot-open boundary.
- [x] Inspect `host_argument_transaction_registry_wal_unix_fallback_test.go`: it already covers FIFO replacement during snapshot-temp cleanup using `O_NONBLOCK`; that is a separate path and does not cover portable snapshot opening.
- [ ] Add a subprocess-bounded FIFO replacement regression for `openHostArgumentTransactionWALSnapshotWithHook` on a target using `host_argument_transaction_registry_wal_fs_other.go`; preserve the existing deterministic regular-file replacement test.
- [ ] Evaluate whether each remaining fallback target can use a platform-specific nonblocking/no-follow open primitive. Do not change the shared fallback to a platform-specific syscall without build-tag isolation and native target validation.
- Validation status: source/test inspection only; no Go 1.26 test or cross-build executed. CI/Actions remain excluded.

---

## 2026-12-28 — Refine fallback FIFO scope and existing test patterns

- [x] Recheck build constraints before generalizing the WAL snapshot finding: `host_argument_transaction_registry_wal_fs_other.go` is selected only when the target is not Linux, Windows, Darwin, FreeBSD, OpenBSD, NetBSD, DragonFly, AIX, or Solaris. Darwin/BSD/AIX/Solaris have dedicated descriptor-relative snapshot readers; the pathname fallback finding must not be attributed to those targets.
- [x] Confirm the recovery epoch reader fallback is broader (`!linux && !windows`) and therefore remains a separate, wider portability concern than the WAL snapshot fallback.
- [x] Inspect the existing Unix receipt-journal FIFO regression in `host_argument_transaction_mutation_receipt_read_other_unix_test.go`: it uses a bounded wait and opens a FIFO writer after timeout to release a potentially blocked reader before failing. This is a useful cleanup pattern, but it is not a subprocess hard-timeout test and does not exercise WAL/epoch snapshot paths.
- [x] Resolve the WAL `fs_other` target set using `go tool dist list` plus Go build-tag aliases: after Android→Linux, iOS→Darwin, and illumos→Solaris matching, the remaining targets are `js`, `plan9`, and `wasip1`. These do not provide a POSIX named-pipe test target; do not add an inapplicable FIFO regression to this fallback. Preserve deterministic regular-file replacement coverage instead.
- [ ] For the broader epoch fallback, split Unix-like targets from non-Unix targets if introducing `O_NONBLOCK|O_NOFOLLOW` via `x/sys/unix`; preserve a portable implementation for targets without those flags and state its limits.
- Validation status: build-tag and source inspection only; no Go 1.26 native test or cross-build executed. CI/Actions remain excluded.

---

## 2026-12-28 — Correct WAL fallback FIFO target assumptions

- [x] Use Bash `go tool dist list` and `go help buildconstraint` to resolve implicit GOOS aliases: Android also matches Linux, iOS also matches Darwin, and illumos also matches Solaris.
- [x] Derive the actual `host_argument_transaction_registry_wal_fs_other.go` target set from its build constraint: among the listed GOOS values, only `js`, `plan9`, and `wasip1` remain. The earlier suggestion to target illumos for this fallback was incorrect because illumos selects the Solaris implementation.
- [x] Correct the active queue: do not add a POSIX FIFO regression to the WAL `fs_other` target set. Keep its deterministic regular-file replacement coverage; prioritize FIFO tests for the broader epoch fallback only on Unix-like targets that can create named pipes.
- [ ] Split the epoch fallback by supported OS capability and add a FIFO-safe reader implementation for applicable Unix targets; retain an explicit conservative fallback for targets without the required open flags/APIs.
- Validation boundary: only Go toolchain metadata/build-tag resolution was run under local Go 1.23.2. No repository checkout, project test, cross-build, or production edit. Go 1.26 environment gate remains open; CI/Actions excluded.

---

## 2026-12-28 — Identify an existing Unix FIFO regression failure in receipt reading

- [x] Re-read `host_argument_transaction_mutation_receipt_read_other.go`: its `!linux` implementation performs `Lstat` followed by blocking `os.Open`, then validates descriptor identity. A FIFO substituted before/during the open can block before the later checks.
- [x] Re-read `host_argument_transaction_mutation_receipt_read_other_unix_test.go`: `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking` runs that reader against a FIFO and waits two seconds. On timeout it opens a writer to release the blocked reader, then calls `t.Fatal`. Thus the test is a failure detector, not evidence that the current reader passes; source inspection predicts a failure on FIFO-capable targets selecting the `!linux` reader.
- [x] Confirm the existing Unix test's target set (`aix || darwin || dragonfly || freebsd || netbsd || openbsd || solaris`) and that the repository already depends on `golang.org/x/sys/unix`. Existing Darwin/BSD/AIX/Solaris WAL implementations demonstrate descriptor-relative `openat` and nonblocking/no-follow flags on several of those targets, but do not by themselves prove every Unix target's exact API availability.
- [x] Reconfirm the Recovery Epoch fallback has the same Lstat-to-blocking-Open weakness, with broader `!linux && !windows` selection; its generic helper additionally caps the read at nine bytes only after open succeeds.
- [ ] Fix the Unix receipt reader with a platform-scoped nonblocking/no-follow open, validate regular-file type before reading, and retain the existing frame-size validation. Keep a separate conservative reader for targets without those primitives.
- [ ] Apply the same capability split to Recovery Epoch reader; use directory-relative open where supported and preserve the nine-byte bound.
- [ ] Run `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking`, receipt corruption/frame-boundary tests, and epoch symlink/FIFO/high-water tests natively on Go 1.26 for each affected target. Do not mark these tests passing from static inspection.
- Finding classification: deterministic source-level defect in the current Unix receipt reader/test contract; runtime test has not been executed in this environment. No production code changed in this review because no Go 1.26 checkout/native Unix runner is available. CI/Actions excluded.

---

## Latest source-review notes (2026-12-28)


### 2026-12-28 — Recheck Windows root-relative recovery-gate open and timeout coverage

- [x] Re-read `openWindowsRecoveryGateAtRoot`: it pins the verified root directory handle, uses relative `NtCreateFile` with `FILE_OPEN_REPARSE_POINT` and no delete sharing, then verifies the returned handle is a regular non-reparse disk file. Existing-entry handling is an exclusive `FILE_CREATE` followed by `FILE_OPEN` on the name-collision path; it does not block on the package-local semaphore while the OS lock is held.
- [x] Re-read `acquireHostArgumentTransactionMutationBatchRecoveryGateWithOpener`: local semaphore wait is context-selectable; the native open itself is synchronous and has no cancellation primitive in this wrapper; after open, cancellation is checked before attempting the nonblocking OS lock and again after lock/identity validation.
- [x] Confirm existing coverage includes root replacement rejection, regular gate creation, root-relative competing-process serialization, and injected opener/validation cancellation cleanup. The injected opener test does not establish cancellation of a blocked native `NtCreateFile` call.
- [x] Review conclusion: no deterministic source-level deadlock was established. The reported stack's `0s` elapsed time remains consistent with the suite-wide timeout firing as this test began. Do not add an async goroutine wrapper around the native open: without a cancellable kernel operation that could leak a blocked goroutine and file/root handles.
- [ ] Obtain isolated Go 1.26.5 Windows results for `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` and `TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary`; if the former still hangs, capture its own timeout stack and elapsed time before changing native gate behavior.
- Validation: GitHub source review only. No local checkout, Windows runtime, Go 1.26.5 execution, or cross-build was available in this session. CI/Actions remain excluded.


### 2026-12-28 — Verify ambiguous recovery-lease publication failure contract

- [x] Re-read `TestRecoveryLeaseAcquireUsesInjectedDirectorySyncBoundary` and the `Acquire` publication sequence. The existing contract intentionally returns no lease when the post-publication directory sync fails, while retaining the visible marker: the sync result is ambiguous, so the store must fail closed rather than silently roll back ownership state.
- [x] Confirm the regression test requires explicit, externally verified stale-owner cleanup before that marker can be reclaimed. This is deliberate crash-safety behavior, not an orphan that may be automatically deleted or a safe case for Acquire to return a lease alongside an error.
- [x] Confirm the epoch sync-failure regression separately consumes the uncertain epoch and ensures the next acquisition advances to the next value instead of reusing it.
- [ ] Keep native Go 1.26.5 execution of the lease publication, epoch high-water, and Windows takeover regressions as an open validation gate; source inspection does not establish runtime success.
- Validation: existing test and production source reviewed on GitHub; no code changed and no test executed in this session. CI/Actions remain excluded.


### 2026-12-28 — Bind lease release authorization to an intact stale-cleanup audit

- [x] Re-read the release path: when the active marker is absent, a lease object may complete release only after finding a verified stale-cleanup audit bound to the exact original marker digest and operation identity.
- [x] Add `TestRecoveryLeaseReleaseRejectsTamperedStaleCleanupAudit`: acquire a lease, perform explicitly verified stale cleanup, alter the persisted audit's marker digest, and assert that the old lease's `Release` fails with the stale-epoch error instead of accepting the altered evidence.
- [ ] Run this regression together with `TestVerifiedStaleLeaseCleanupWaitsForInFlightReceiptPublication`, `TestMutationBatchRecoveryLeaseReleaseRejectsUnexpectedMissingMarker`, and the two Windows takeover/fencing regressions on Go 1.26.5.
- Validation: test added by source update only; it has not been executed in this environment. No claim of test success. CI/Actions remain excluded.


### 2026-12-28 — Reject ambiguous stale-cleanup audit JSON

- [x] Re-read the cleanup-audit reader and compare its decoder with the lease-marker decoder. The marker decoder rejects duplicate keys, unknown fields, and trailing JSON, but cleanup audits used permissive `json.Unmarshal`, which silently accepts duplicate keys and unknown fields.
- [x] Add a dedicated strict cleanup-audit decoder. It rejects duplicate keys (including case-insensitive aliases accepted by encoding/json), non-object roots, trailing JSON, and unknown fields before returning audit evidence.
- [x] Route stale-cleanup audit verification through the strict decoder; malformed evidence now fails closed rather than being interpreted using encoding/json's last-key-wins behavior.
- [x] Add focused regressions for valid audit JSON, duplicate keys, case-insensitive duplicate aliases, unknown fields, and trailing JSON in the existing consolidated `host_argument_test.go`.
- [ ] Execute the focused decoder and stale-cleanup release regressions under Go 1.26.5, followed by the relevant lease tests and full package suite. This environment has no repository checkout and cannot run the required native Windows validation.
- Validation: source and test changes committed directly to `main`; no local Bash test was run. CI/Actions remain excluded.


### 2026-12-28 — Record Windows Recovery Lease Release timeout after publisher-error regression

- [x] Record the user-reported `go test ./... -json -timeout=300s` result: exit 1 after the five-minute package timeout, with `TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError` as the only reported active test.
- [x] Trace the supplied stack to `lease.Release()` -> `removeRecoveryEntryAtRoot` -> deferred `dir.Close()` -> Windows `CloseHandle` at `host_argument_transaction_recovery_lease_marker_root_windows.go:77`. The publisher callback and its injected error assertions occur before the deferred Release, so the evidence localizes the stall to cleanup after publication-error propagation, not to the publisher callback.
- [x] Inspect the Windows removal implementation: it opens a read-only child handle, verifies exact bytes and identity, reopens the same entry with DELETE access, marks that handle for deletion, closes the child handle, then returns through the directory-handle close defer. The stack alone does not establish whether the kernel close is blocked by pending deletion, a filesystem/filter driver, or another Windows handle interaction.
- [ ] Re-run `go test . -run '^TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError$' -count=1 -v -timeout=45s` on Go 1.26.5 Windows with an outer command timeout above 60 seconds, preserving the complete stack if it reproduces.
- [ ] Run the successful Windows root-relative marker removal regression `TestRecoveryLeaseMarkerRootReadAndRemove` independently. Do not use `TestRecoveryLeaseMarkerRootRemovalRejectsReplacedContents` as the unlink-path probe: it rejects changed bytes before reaching the delete operation and therefore cannot exercise the hanging successful-removal path. Then run the Release regression independently to distinguish low-level removal from lease lifecycle.
- [ ] Add narrowly scoped phase diagnostics or an injectable close boundary only after the isolated run confirms the exact blocking phase; do not weaken pinned-root deletion, skip closing handles, or change publisher error propagation as a speculative workaround.
- Validation: user-reported full-suite run failed by timeout; no local checkout or Windows runtime is available in the assistant execution container. No test pass is inferred. CI/Actions remain excluded.


### 2026-12-28 — Correct the Windows marker-removal isolation probe

- [x] Inspect the existing positive-path regression `TestRecoveryLeaseMarkerRootReadAndRemove`: it writes a marker, reads it, calls `removeRecoveryEntryAtRoot` with matching bytes, and verifies the entry is absent. This is the correct isolated probe for the successful unlink path.
- [x] Correct the prior diagnostic recommendation: `TestRecoveryLeaseMarkerRootRemovalRejectsReplacedContents` intentionally supplies mismatching expected bytes and returns before opening the DELETE handle or calling `NtSetInformationFile`; it cannot reproduce a hang at the directory-handle close after successful deletion.
- [ ] Run `go test . -run '^TestRecoveryLeaseMarkerRootReadAndRemove$' -count=1 -v -timeout=45s` on Go 1.26.5 Windows. If it times out at the same directory CloseHandle, the problem is in the low-level successful removal path and not specific to Lease.Release.
- [ ] If the positive low-level removal test passes, run `go test . -run '^TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError$' -count=1 -v -timeout=45s` and compare the Release path. Keep the outer shell/reply timeout above 60 seconds so the Go timeout stack is preserved.
- Validation: source/test inspection only; no local checkout or Windows runtime is available here. No tests executed. CI/Actions remain excluded.


### 2026-12-28 — Confirm the Go 1.26.5 Windows close boundary

- [x] Inspect the Go 1.26.5 Windows runtime source used by the reported toolchain. `internal/poll.(*FD).Close` decrements the descriptor reference and waits for destruction; `FD.destroy` unregisters the poller and calls `syscall.CloseHandle` for ordinary file handles. This is consistent with the supplied stack and confirms the observed block is inside the native handle-close call, not in the lease mutex, marker read, or Go file I/O path.
- [x] Re-check `removeRecoveryEntryAtRoot`: the read handle is explicitly closed before the delete-capable handle is opened; the delete-capable child handle is explicitly closed after the synchronous `NtSetInformationFile(FileDispositionInformation)` call; only then does the deferred parent directory handle close run. The source uses a synchronous child handle and validates the NTSTATUS/IO_STATUS_BLOCK, but source inspection cannot establish why the filesystem blocks while closing the parent handle.
- [ ] Use the positive-path test `TestRecoveryLeaseMarkerRootReadAndRemove` as the first Windows isolation run, then compare with `TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError`. If the positive-path test reproduces, add phase-level test instrumentation around directory open, child open/read/close, disposition call, delete-handle close, and parent close before changing production behavior.
- Validation: Go 1.26.5 runtime source and repository source inspected remotely; no project tests executed because this environment has no checkout or Windows runtime. No production change is justified yet. CI/Actions remain excluded.


### 2026-12-28 — Review Go os.File wrapping of native Windows directory handles

- [x] Trace the directory-handle construction in `openHostArgumentTransactionStoreDirectoryPlatform`: `CreateFile` returns a synchronous directory handle, `os.NewFile` wraps it, metadata and reparse-point checks run, and callers later pass `dir.Fd()` as `OBJECT_ATTRIBUTES.RootDirectory` to synchronous `NtCreateFile` calls.
- [x] Compare with Go 1.26.5 Windows `os.File.Fd` and `internal/poll.FD.Close/destroy`: `Fd` disassociates the handle from IOCP before exposing it; Close waits for FD destruction, which ultimately invokes `CloseHandle`. No project-owned asynchronous operation or outstanding read on the parent directory handle is apparent in the inspected removal path.
- [x] This reduces (but does not eliminate) the likelihood that an outstanding Go file-I/O operation is keeping the parent directory descriptor alive. It does not explain a native `CloseHandle` stall, and it is not sufficient evidence to change the handle wrapper or bypass `os.File.Close`.
- [ ] On the affected Windows host, run `TestRecoveryLeaseMarkerRootReadAndRemove` first. If it reproduces, instrument only the test path with phase logs immediately before/after directory open, child read close, DELETE-handle open, `NtSetInformationFile`, DELETE-handle close, and parent close. Capture whether the native call returns and whether the child entry is absent before the parent close.
- Validation: remote source review only; no Go tests executed. No production changes. CI/Actions excluded.


### 2026-12-28 — Corrected Windows os.File runtime interpretation

- [x] Inspect Go 1.26.5 `internal/syscall/windows.IsNonblock`: it queries `FileModeInformation` with `NtQueryInformationFile` and classifies handles carrying synchronous-I/O mode bits as blocking.
- [x] The project's directory `CreateFile` flags do not include `FILE_FLAG_OVERLAPPED`, and the native child opens explicitly request `FILE_SYNCHRONOUS_IO_NONALERT`. Therefore `os.NewFile` wraps these as blocking handles; subsequent `dir.Fd()` does not disassociate an IOCP association because the descriptor is not pollable/overlapped. Correct the earlier shorthand that implied this path necessarily disassociates IOCP.
- [x] Go's `os.NewFile` does perform the `IsNonblock` query during wrapping, but that occurs immediately after handle creation, before this path issues child operations. The supplied hang stack is later in `CloseHandle`; there is no evidence that the initial mode query is the reported blocking point.
- [ ] Keep the next experiment unchanged: run the positive-path `TestRecoveryLeaseMarkerRootReadAndRemove` on the affected Windows host; if it reproduces, collect phase logs around the native operations before making a production change.
- Validation: Go 1.26.5 source inspection and repository source inspection only; no project tests executed. No production changes. CI/Actions excluded.


### 2026-12-28 — Cross-path check of Windows pinned-directory close

- [x] Confirm the pinned root is opened by `CreateFile` with read-attributes, synchronize, list-directory, and add-file access, shared read/write/delete, and backup-semantics plus open-reparse-point flags. It is then checked for directory type, captured identity, and non-reparse status.
- [x] Compare the marker removal path with independent Windows code paths: `cleanupRecoveryTempsAtRootWithEnumerationHook`, `cleanupHostArgumentTransactionStoreOrphanTemps`, marker reads, marker publication, and directory sync all open the same pinned-root abstraction and close the resulting `os.File` handle. The temp cleanup and staging cleanup paths also perform child unlink operations before closing the root handle.
- [x] This indicates the observed parent-directory `CloseHandle` stall may be a shared pinned-directory-handle lifecycle issue rather than unique to marker removal. It is not proof: these paths may differ in filesystem state, access pattern, or whether the directory contains pending-delete entries.
- [x] The shared close path means a useful discriminating experiment should compare: (1) open/validate/close an otherwise idle pinned directory; (2) open/read/close a child then close the directory; (3) open DELETE child, mark delete, close child, then close directory. Keep each case in an isolated temporary directory and log before/after each close. This can be implemented as Windows-only tests using the existing helpers, without weakening production behavior.
- [ ] Do not change production handle flags or replace `os.File.Close` until the above cases run on the affected Windows filesystem. In particular, do not remove the parent close or ignore close errors.
- Validation: source inspection only; no Go tests executed. CI/Actions excluded.


### 2026-12-28 — Add isolated Windows pinned-directory close probes

- [x] Added Windows-only `TestWindowsPinnedDirectoryCloseStages` in the existing Windows platform test file, with three independent subtests: idle directory open/close; child open/read/close followed by parent close; and DELETE child open/disposition/close followed by parent close.
- [x] Each operation emits a `t.Log` stage marker. Run with `-v` and a bounded Go timeout to identify the last completed native-handle boundary if the affected host stalls.
- [x] The delete case verifies the child pathname is absent after the DELETE handle closes and before the parent directory close, separating namespace completion from the final parent-handle close.
- [ ] Execute on the affected Windows host before changing production handle behavior. Suggested command: `go test . -run '^TestWindowsPinnedDirectoryCloseStages$' -count=1 -v -timeout=60s`; keep the outer command timeout above 75 seconds so the Go timeout stack is retained.
- Validation: source edit only; no Windows runtime available in this environment. No Go tests claimed. CI/Actions excluded.


### 2026-12-28 — Avoid redundant Windows receipt-directory handle close after no-op sync

- [x] Triage the new Windows timeout in `TestMutationBatchReconcilesInOrderAndPersistsEachReceipt`: the stack reaches `FileHostArgumentTransactionMutationReceiptStore.Save -> syncRoot -> syncHostArgumentTransactionStoreDirectory -> dir.Close -> CloseHandle`.
- [x] Confirm Windows reports receipt directory-entry sync as unsupported and `syncWALSnapshotDirectory` is a no-op on `!unix`. The previous receipt `syncRoot` path nevertheless opened a verified directory handle solely to run that no-op and immediately close the handle.
- [x] Change the default receipt `syncRoot` path to skip this redundant open/close when `DirectorySyncSupported()` is false. The Save call sites reach this boundary only after journal reading/validation or publication through the verified pinned-directory path. Explicit injected `syncDirectory` callbacks retain their existing root-validation and error-propagation behavior; platforms with real directory sync retain the platform implementation.
- [x] Existing tests already cover observable injected sync failures, retry after ambiguous publication, directory-sync capability reporting, removed roots, and replacement directories. These paths were reviewed as regression coverage; they were not executed in this environment.
- [ ] Run the focused Windows regression first: `go test . -run '^(TestMutationBatchReconcilesInOrderAndPersistsEachReceipt|TestFileMutationReceiptStoreDirectorySyncCapabilityMatchesPlatformImplementation|TestFileMutationReceiptStoreReportsRemovedDirectory|TestFileMutationReceiptStoreRejectsBackingPathReplacedByFile|TestFileMutationReceiptStoreRejectsBackingDirectoryReplacedByDirectory)$' -count=1 -v -timeout=90s`. Then run the previously added `TestWindowsPinnedDirectoryCloseStages` separately to continue diagnosing the broader CloseHandle issue.
- Validation: remote source change and test-coverage review only. No Go tests executed; Windows runtime is unavailable in this environment. CI/Actions excluded.


### 2026-12-28 — Isolate Windows recovery-epoch child-handle close

- [x] Triage `TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion`: the new stack no longer points at receipt-directory sync. It stops in `readRecoveryEpochFileAtRecoveryRoot` at the deferred `file.Close()`, after the epoch file has been opened relative to the pinned recovery root, metadata-validated, and read.
- [x] Confirm the Windows epoch reader closes the child epoch file before the deferred parent directory handle. The reported stack identifies the child file's `CloseHandle`, not the receipt store's directory-sync path. The earlier receipt sync optimization therefore does not address this independent close boundary.
- [x] Extend `TestWindowsPinnedDirectoryCloseStages` with `read-recovery-epoch-through-pinned-root`, which writes a valid eight-byte epoch counter and invokes the exact production Windows reader. This complements the generic child-read/parent-close probe and isolates the epoch reader's complete open/validate/read/child-close/parent-close sequence.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root$' -count=1 -v -timeout=60s` on the affected Windows host. Compare with the existing `read-child-then-close-directory` subtest and capture the final stage.
- [ ] If the epoch-reader probe hangs, collect a second stack and filesystem/antivirus context before changing handle access flags or replacing `os.File.Close`. Do not skip closing the epoch handle: that would leak handles and weaken lifecycle guarantees.
- Validation: remote source inspection and Windows-only test addition; no Go tests executed here. CI/Actions excluded.
 -count=1 -v -timeout=60s` passed (exit 0). This confirms the corrected stale-owner atomic-host-boundary regression passes independently; it does not validate the full package or the other test that appeared in the earlier timeout stack.
- [ ] Run `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` independently under Go 1.26.5 Windows, then run it together with `TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary`. The second reported test previously appeared in the timeout stack with `(0s)` elapsed and was inside the Windows gate-open syscall when the package-wide 5-minute alarm fired. The report does not establish an isolated hang; use a dedicated timeout before diagnosing a gate deadlock.
- [ ] Re-run the full package suite with a test timeout comfortably above 5 minutes and an outer command timeout that also exceeds it. The user's command wrapper currently reports its own timeout at 5m15s, so a longer Go `-timeout` alone will not help unless the outer execution limit is raised too.
- [x] Review the Windows recovery-gate open path and the existing cancellation regressions. The production opener performs synchronous `NtCreateFile` before the caller's post-open context check; the cancellation-during-open test exercises a deliberately blocked injected opener, not a blocked native filesystem syscall. The reported stack identifies the syscall active at the package alarm, but because the test had just started (`0s`) it does not prove the native open itself hung. Do not alter gate semantics until the second test is run alone with a dedicated timeout and its own elapsed-time/stack evidence.
- Validation: test assertion change committed as `6670fe9`; no test execution occurred in the assistant environment.

## 2026-12-28 — Make Recovery Lease Marker publication platform-API aware

- [x] Audit the complete marker lifecycle after the read/remove hardening. Publication still used `publishRecoveryLeaseMarkerAtRootWithOps` with joined pathnames on every non-Linux/non-Windows Unix target, so the root could be replaced between validation and link creation.
- [x] Add a descriptor-relative Unix publisher for Darwin, DragonFly, FreeBSD, NetBSD, and OpenBSD. It opens and verifies the root directory, creates the private temp entry with `openat(O_CREAT|O_EXCL|O_NOFOLLOW)`, writes and syncs the inode, publishes with no-replace `Linkat`, unlinks the private name relative to the same directory descriptor, and syncs the directory when the platform reports support.
- [x] Narrow the `Linkat` implementation build constraint to the five targets that actually expose `unix.Linkat` in `golang.org/x/sys v0.28.0`.
- [x] Add an AIX/Solaris-specific publisher that retains the existing no-replace path-based fallback. Source inspection found `Openat` and `Unlinkat` declarations but no `Linkat` wrapper for AIX or Solaris in this dependency version; do not make unsupported API calls or claim equivalent root-path race protection on these two targets.
- [x] Add regression tests for successful publication, temp-name cleanup, existing final-name no-replace behavior, and rejection of a replaced root identity.
- [ ] Execute the marker publish/read/remove regressions, full Windows suite, and the seven-target Unix cross-build matrix under Go 1.26.5. The user's last reported command only confirmed `go version`; no project test result has been supplied for these commits.
- Security boundary: descriptor-relative publication is implemented only where `Linkat` is available. AIX/Solaris retain a documented pathname fallback. Descriptor-relative removal still has a final same-name replacement window before `unlinkat`. CI/Actions were not inspected.

## 2026-12-28 — Pin the Unix Recovery Lease Marker root during removals

- [x] Audit the removal path separately from the root-relative reader. The existing `removeRecoveryEntryAtRoot` lived in the generic `!linux && !windows` fallback and used joined pathnames plus `os.Remove`, so Unix root-path replacement could redirect the final unlink despite the newly pinned read path.
- [x] Narrow `host_argument_transaction_recovery_lease_marker_root_fallback.go` to non-Linux/non-Windows/non-listed-Unix targets.
- [x] Add `host_argument_transaction_recovery_lease_marker_remove_unix.go`. It opens and identity-checks the root directory, uses `openat` with `O_NOFOLLOW|O_NONBLOCK` to inspect the entry, verifies inode identity and exact bounded contents, revalidates the root pathname, reopens the entry relative to the pinned directory, and unlinks through `unlinkat`.
- [x] Add deterministic tests for a root replacement after the initial metadata check and a same-content entry replacement. The root replacement must not redirect deletion into the replacement directory; the same-content replacement must not be mistaken for the originally inspected inode.
- [x] Inspect `golang.org/x/sys v0.28.0` Unix syscall declarations: `Openat` and `Unlinkat` are declared for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris. This is source/API inspection only, not cross-compilation.
- [ ] Run the new removal regressions and the complete Unix reader/epoch/receipt test matrix with Go 1.26.5; run the full Windows suite and Unix cross-builds. No tests were executed by the assistant in this iteration.
- Security boundary: descriptor-relative `unlinkat` prevents root pathname replacement from redirecting the operation. A final same-name replacement can still race between the last identity check and `unlinkat`; this fallback therefore retains the trusted, owner-controlled recovery-directory assumption and does not claim an atomic inode-bound unlink. CI/Actions were not inspected.

## 2026-12-28 — Pin the Unix Recovery Lease Marker root during reads

- [x] Inspect the portable `readRecoveryLeaseMarkerAtRoot` path: it validated the root pathname and then reopened the marker by a joined pathname, leaving a root-directory replacement window between validation and entry open.
- [x] Remove the generic pathname-based root-read implementation from `host_argument_transaction_recovery_lease_marker_root_fallback.go` while retaining its portable removal fallback.
- [x] Add `host_argument_transaction_recovery_lease_marker_root_unix.go`: open the store directory, compare the opened directory identity to the expected root, then use `unix.Openat(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; reject non-regular files and retain the 64 KiB bound.
- [x] Preserve the pathname-based root-reader fallback for JS/WASI and other non-Linux/non-Windows/non-Unix targets in `host_argument_transaction_recovery_lease_marker_root_other.go`; the Unix split must not leave those build targets without an implementation.
- [x] Extend the existing Unix marker reader test file with root-relative regular-file, symlink, and FIFO cases; keep tests consolidated within the same module test file.
- [ ] Validate direct and root-relative marker tests on Go 1.26.5 for supported Unix targets and run the full Windows suite. No tests were executed by the assistant in this iteration.
- Verification boundary: implementation and regression tests are committed; compile/runtime success remains unverified. CI/Actions were not inspected.

## 2026-12-28 — Harden portable Unix Recovery Lease Marker reads

- [x] Record the user-reported toolchain: `go1.26.5 windows/amd64`. This confirms Go 1.26 is available on the user's Windows host; it does not establish that the full suite passed or that Unix cross-builds ran.
- [x] Inspect `host_argument_transaction_recovery_lease_marker_read_other.go`: its `Lstat` then `OpenFile` sequence lacked `O_NOFOLLOW` on Unix. A raced symlink could be followed; a raced FIFO was not covered by a portable Unix-specific regression.
- [x] Narrow the generic marker-reader build constraint so AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris select a dedicated Unix implementation while Windows retains the generic implementation.
- [x] Add `host_argument_transaction_recovery_lease_marker_read_unix.go`: preserve the invocation-scoped post-Lstat test hook and identity/size checks, but open with `unix.Open(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; inspect the opened descriptor and reject non-regular files before accepting up to 64 KiB.
- [x] Add `host_argument_transaction_recovery_lease_marker_read_unix_test.go` for exact/over-limit reads, symlink rejection, and FIFO nonblocking behavior.
- [ ] Run the Windows full suite under the user's Go 1.26.5 environment, then run Unix tests and the seven-target Unix cross-build matrix. No test command has been executed by the assistant in this iteration.
- Verification boundary: implementation and tests are committed; source inspection does not establish compilation or runtime success. CI/Actions were not inspected.

## 2026-12-28 — Fix duplicate portable receipt symlink test declaration

- [x] Record the user-reported `go test ./... -json -timeout=300s` compile failure: `TestPortableReceiptJournalReaderRejectsSymlink` was declared both in `host_argument_test.go` and `host_argument_transaction_mutation_receipt_read_other_test.go`; package compilation stopped before running tests (zero failing test cases).
- [x] Keep the existing cross-platform symlink regression in `host_argument_test.go` (it skips Linux, where the portable pathname reader is not used).
- [x] Remove only the duplicate declaration from `host_argument_transaction_mutation_receipt_read_other_test.go`; retain its regular-file and directory rejection coverage.
- [ ] Re-run `go test ./... -json -timeout=300s` under the project's Go 1.26 toolchain and inspect the full JSON output for subsequent compile/runtime failures. The fix is committed remotely, but no local Bash execution is available in this assistant container.
- Verification boundary: this resolves the specific duplicate symbol visible in the supplied compiler diagnostic by source inspection; it is not a test pass. CI/Actions were not inspected.

## 2026-12-28 — Harden portable Unix Recovery Epoch reads

- [x] Re-read the current portable epoch fallback and confirm it still performs pathname-based checks before a potentially blocking open; the fallback read cap is applied only after open succeeds.
- [x] Add `host_argument_transaction_mutation_batch_recovery_epoch_read_unix.go`: open the verified store directory, compare its descriptor identity with the expected root, then use `unix.Openat(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; reject non-regular descriptors before reading at most nine bytes.
- [x] Narrow `host_argument_transaction_mutation_batch_recovery_epoch_read_fallback.go` so the Unix implementation owns AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris targets while Linux and Windows keep their existing specialized implementations.
- [x] Add `host_argument_transaction_mutation_batch_recovery_epoch_read_unix_test.go` covering regular-file reads and the nine-byte bound, symlink rejection, and nonblocking FIFO rejection. The test uses the existing x/sys Unix dependency; no unrelated production abstraction was introduced.
- [ ] Run the new Unix epoch tests, receipt reader tests, epoch high-water/corruption tests, and Go 1.26 cross-builds on all affected targets. No Bash test command ran because this execution container has no checkout and only Go 1.23.2.
- Verification boundary: source edits were committed to `main`; implementation and tests have not been compiled or executed here. Do not report tests as passing. CI/Actions were not inspected.


## 2026-12-28 — Implement nonblocking Unix receipt journal open

- [x] Reconfirm `main` as the only branch used for this iteration. Existing non-main branches were left untouched.
- [x] Replace the Unix receipt-reader path's `Lstat` + blocking `os.Open` sequence with `unix.Open(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; inspect the opened descriptor and reject non-regular files before reading the bounded journal frame.
- [x] Scope the generic pathname reader to targets outside the Unix build-tag set, so Unix targets select the nonblocking implementation while Linux retains its existing specialized implementation.
- [x] Reuse the existing `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking` in `host_argument_transaction_mutation_receipt_read_other_unix_test.go`; no new test file was created.
- [ ] Run the FIFO regression, receipt frame/corruption tests, and cross-builds for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris using Go 1.26. The existing regression is present but has not been executed in this environment.
- [ ] Review whether the same portable fallback risk in Recovery Epoch warrants a corresponding capability split after receipt-reader validation.
- Verification boundary: source changes are committed; no Bash test, vet, or cross-build ran. Do not report the regression as passing. CI/Actions were not inspected.


## 2026-12-28 — Recheck remote main and strengthen stale-lease handoff evidence

- [x] Reconfirm the remote default branch is `main`; branch listing also shows an existing `test/gosub-three-level-loop-boundaries` branch. Leave it untouched; all ongoing work remains restricted to `main`. Latest reviewed code/test change remains `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`.
- [x] Inspect commit `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`: it strengthens `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` to require the precise `ErrHostArgumentTransactionMutationReceiptStaleEpoch` from the predecessor's `Release()`, and compares successor marker bytes before/after the stale release before validating the successor lease. This is test-only; no production behavior changed in that commit.
- [x] Re-read the updated integration test in `host_argument_test.go` and confirm its assertions cover durable receipt state/epoch, stale predecessor Save rejection, exact stale Release classification, byte-for-byte successor marker preservation, and successor lease validity.
- [ ] Execute `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` and adjacent lease lifecycle tests on Go 1.26 in the supported Bash environment. Source inspection is not a test pass.
- [ ] Keep the Go 1.26 environment gate open: this execution environment has Go 1.23.2, no repository checkout, and DNS resolution for `github.com` fails. A direct Bash `git ls-remote` attempt exited 128 with `Could not resolve host: github.com`; do not claim local Git status, tests, or commits.
- [ ] Resume with the active validation sequence above once a Go 1.26 checkout is available. Do not make production changes without a reproducible defect and runtime evidence.
- Verification boundary: no project test or vet command ran in this iteration. CI/Actions were not inspected.

---

## 2026-12-28 — Audit file-backed recovery lease release fencing

- [x] Recheck repository metadata: default branch is `main`; the remote branch listing contains `main` and an existing `test/gosub-three-level-loop-boundaries`. Do not create, switch to, modify, or delete the latter; this workflow remains on `main`.
- [x] Review `host_argument_transaction_mutation_batch_recovery_lease.go` acquisition and release paths. Acquisition checks for an existing marker before allocating a fencing epoch, allocates the epoch before marker publication, publishes with no-replace semantics, and syncs the directory before returning the lease.
- [x] Review `fileHostArgumentTransactionMutationBatchRecoveryLease.Release`: it serializes through the operation gate; distinguishes an unexpected missing marker from a same-call unlink awaiting directory-sync retry; validates a changed marker as a newer owner only when identity fields match and the successor epoch is greater; refuses to remove a changed marker; and marks the lease released only after directory sync succeeds.
- [x] Cross-check the existing takeover regression in `host_argument_test.go`: stale predecessor Release must return the stale-epoch sentinel, leave successor marker bytes unchanged, and leave the successor lease valid.
- [ ] Execute the takeover regression plus missing-marker, directory-sync retry, stale-cleanup audit, and concurrent Release lifecycle tests with Go 1.26. Static source review is not runtime verification.
- [ ] Environment gate remains open: this Bash environment has Go 1.23.2, no local checkout, and failed GitHub DNS resolution. No project test, vet, or build ran in this iteration.
- Review outcome: no reproducible production defect established; do not change lease implementation without runtime evidence. CI/Actions remain excluded.

---

## 2026-12-28 — Review fencing-epoch readers and platform implementations

- [x] Inspect the Linux epoch reader and writer in `host_argument_transaction_mutation_batch_recovery_epoch_read_linux.go` and `host_argument_transaction_mutation_batch_recovery_epoch_write_linux.go`. Directory-relative `openat` uses `O_NOFOLLOW|O_NONBLOCK`, verifies regular-file type before reading, and caps the counter read at nine bytes; publication stages and syncs the eight-byte counter before rename and directory sync.
- [x] Inspect Windows epoch reader: it opens relative to the verified store directory, rejects directory/reparse attributes and non-regular handles, and limits reads to nine bytes.
- [x] Identify an additional portable-fallback hardening target in `host_argument_transaction_mutation_batch_recovery_epoch_read_fallback.go` / `host_argument_transaction_mutation_batch_recovery_epoch_write_fallback.go`: the reader performs `Lstat` followed by blocking pathname `Open`, then `SameFile`; a hostile replacement with a FIFO between those calls can block before descriptor validation. The fallback does cap bytes after opening, but that does not prevent the open-time race.
- [ ] Add a deterministic, bounded regression for epoch-reader path replacement where supported, and evaluate a platform-safe nonblocking/no-follow fallback or explicitly document the residual race on platforms without such primitives. Do not claim the Lstat/Open check removes the race.
- [ ] Run epoch corruption, symlink, FIFO, and high-water persistence tests on native Go 1.26 targets, including the portable fallback target.
- Review outcome: Linux and Windows reader paths appear bounded and reject special files based on source inspection; portable fallback retains a check-to-open race. No production edit made because target-platform reproduction and validation are unavailable in this environment. CI/Actions remain excluded.

---

## 2026-12-28 — Tighten portable epoch-reader regression scope

- [x] Inspect the existing `TestRecoveryEpochReadUsesOpenedRootAndRejectsSymlink` and `TestRecoveryEpochReadRejectsReplacementRootIdentity` coverage in `host_argument_test.go`: they verify regular-file reads, symlink rejection, and replacement-root identity, but do not exercise FIFO/special-file substitution or the Lstat-to-open race.
- [x] Confirm the generic `readRecoveryEpochFile` implementation uses `os.Lstat`, then blocking `os.Open`, then descriptor `Stat`/`SameFile`, and only afterward performs a 9-byte bounded read. Therefore the size bound does not mitigate a FIFO blocking during `Open`.
- [x] Distinguish the platform paths: Linux and Windows route through their own descriptor-relative implementations; the `!linux && !windows` path delegates to the generic pathname reader. The concern is specifically the portable fallback and any other caller of the generic helper, not the Linux/Windows specialized reader.
- [ ] Add a fallback-target FIFO test that runs the reader in a subprocess with a hard timeout (avoid leaking a permanently blocked goroutine); include replacement-race coverage if a deterministic injection seam can be introduced without weakening production behavior.
- [ ] Decide per supported fallback OS whether a native nonblocking/no-follow implementation can be provided; otherwise document the residual race as a platform limitation rather than asserting that `Lstat`/`SameFile` closes it.
- Validation status: source inspection only; no Go 1.26 runtime tests or cross-builds executed in this environment. CI/Actions remain excluded.

---

## 2026-12-28 — Review portable WAL snapshot-open race coverage

- [x] Inspect the portable WAL fallback in `host_argument_transaction_registry_wal_fs_other.go`: `openHostArgumentTransactionWALSnapshotWithHook` performs `Lstat`, then blocking `os.Open`, then descriptor/path identity checks. As with the epoch fallback, the later `SameFile` checks cannot prevent a FIFO substituted between the first two operations from blocking in `Open`.
- [x] Inspect `host_argument_transaction_registry_wal_other_test.go`: deterministic regular-file replacement tests exist for WAL and snapshot opens, but no FIFO replacement test currently exercises the snapshot-open boundary.
- [x] Inspect `host_argument_transaction_registry_wal_unix_fallback_test.go`: it already covers FIFO replacement during snapshot-temp cleanup using `O_NONBLOCK`; that is a separate path and does not cover portable snapshot opening.
- [ ] Add a subprocess-bounded FIFO replacement regression for `openHostArgumentTransactionWALSnapshotWithHook` on a target using `host_argument_transaction_registry_wal_fs_other.go`; preserve the existing deterministic regular-file replacement test.
- [ ] Evaluate whether each remaining fallback target can use a platform-specific nonblocking/no-follow open primitive. Do not change the shared fallback to a platform-specific syscall without build-tag isolation and native target validation.
- Validation status: source/test inspection only; no Go 1.26 test or cross-build executed. CI/Actions remain excluded.

---

## 2026-12-28 — Refine fallback FIFO scope and existing test patterns

- [x] Recheck build constraints before generalizing the WAL snapshot finding: `host_argument_transaction_registry_wal_fs_other.go` is selected only when the target is not Linux, Windows, Darwin, FreeBSD, OpenBSD, NetBSD, DragonFly, AIX, or Solaris. Darwin/BSD/AIX/Solaris have dedicated descriptor-relative snapshot readers; the pathname fallback finding must not be attributed to those targets.
- [x] Confirm the recovery epoch reader fallback is broader (`!linux && !windows`) and therefore remains a separate, wider portability concern than the WAL snapshot fallback.
- [x] Inspect the existing Unix receipt-journal FIFO regression in `host_argument_transaction_mutation_receipt_read_other_unix_test.go`: it uses a bounded wait and opens a FIFO writer after timeout to release a potentially blocked reader before failing. This is a useful cleanup pattern, but it is not a subprocess hard-timeout test and does not exercise WAL/epoch snapshot paths.
- [x] Resolve the WAL `fs_other` target set using `go tool dist list` plus Go build-tag aliases: after Android→Linux, iOS→Darwin, and illumos→Solaris matching, the remaining targets are `js`, `plan9`, and `wasip1`. These do not provide a POSIX named-pipe test target; do not add an inapplicable FIFO regression to this fallback. Preserve deterministic regular-file replacement coverage instead.
- [ ] For the broader epoch fallback, split Unix-like targets from non-Unix targets if introducing `O_NONBLOCK|O_NOFOLLOW` via `x/sys/unix`; preserve a portable implementation for targets without those flags and state its limits.
- Validation status: build-tag and source inspection only; no Go 1.26 native test or cross-build executed. CI/Actions remain excluded.

---

## 2026-12-28 — Correct WAL fallback FIFO target assumptions

- [x] Use Bash `go tool dist list` and `go help buildconstraint` to resolve implicit GOOS aliases: Android also matches Linux, iOS also matches Darwin, and illumos also matches Solaris.
- [x] Derive the actual `host_argument_transaction_registry_wal_fs_other.go` target set from its build constraint: among the listed GOOS values, only `js`, `plan9`, and `wasip1` remain. The earlier suggestion to target illumos for this fallback was incorrect because illumos selects the Solaris implementation.
- [x] Correct the active queue: do not add a POSIX FIFO regression to the WAL `fs_other` target set. Keep its deterministic regular-file replacement coverage; prioritize FIFO tests for the broader epoch fallback only on Unix-like targets that can create named pipes.
- [ ] Split the epoch fallback by supported OS capability and add a FIFO-safe reader implementation for applicable Unix targets; retain an explicit conservative fallback for targets without the required open flags/APIs.
- Validation boundary: only Go toolchain metadata/build-tag resolution was run under local Go 1.23.2. No repository checkout, project test, cross-build, or production edit. Go 1.26 environment gate remains open; CI/Actions excluded.

---

## 2026-12-28 — Identify an existing Unix FIFO regression failure in receipt reading

- [x] Re-read `host_argument_transaction_mutation_receipt_read_other.go`: its `!linux` implementation performs `Lstat` followed by blocking `os.Open`, then validates descriptor identity. A FIFO substituted before/during the open can block before the later checks.
- [x] Re-read `host_argument_transaction_mutation_receipt_read_other_unix_test.go`: `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking` runs that reader against a FIFO and waits two seconds. On timeout it opens a writer to release the blocked reader, then calls `t.Fatal`. Thus the test is a failure detector, not evidence that the current reader passes; source inspection predicts a failure on FIFO-capable targets selecting the `!linux` reader.
- [x] Confirm the existing Unix test's target set (`aix || darwin || dragonfly || freebsd || netbsd || openbsd || solaris`) and that the repository already depends on `golang.org/x/sys/unix`. Existing Darwin/BSD/AIX/Solaris WAL implementations demonstrate descriptor-relative `openat` and nonblocking/no-follow flags on several of those targets, but do not by themselves prove every Unix target's exact API availability.
- [x] Reconfirm the Recovery Epoch fallback has the same Lstat-to-blocking-Open weakness, with broader `!linux && !windows` selection; its generic helper additionally caps the read at nine bytes only after open succeeds.
- [ ] Fix the Unix receipt reader with a platform-scoped nonblocking/no-follow open, validate regular-file type before reading, and retain the existing frame-size validation. Keep a separate conservative reader for targets without those primitives.
- [ ] Apply the same capability split to Recovery Epoch reader; use directory-relative open where supported and preserve the nine-byte bound.
- [ ] Run `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking`, receipt corruption/frame-boundary tests, and epoch symlink/FIFO/high-water tests natively on Go 1.26 for each affected target. Do not mark these tests passing from static inspection.
- Finding classification: deterministic source-level defect in the current Unix receipt reader/test contract; runtime test has not been executed in this environment. No production code changed in this review because no Go 1.26 checkout/native Unix runner is available. CI/Actions excluded.

---

## Latest source-review notes (2026-12-28)


### 2026-12-28 — Recheck Windows root-relative recovery-gate open and timeout coverage

- [x] Re-read `openWindowsRecoveryGateAtRoot`: it pins the verified root directory handle, uses relative `NtCreateFile` with `FILE_OPEN_REPARSE_POINT` and no delete sharing, then verifies the returned handle is a regular non-reparse disk file. Existing-entry handling is an exclusive `FILE_CREATE` followed by `FILE_OPEN` on the name-collision path; it does not block on the package-local semaphore while the OS lock is held.
- [x] Re-read `acquireHostArgumentTransactionMutationBatchRecoveryGateWithOpener`: local semaphore wait is context-selectable; the native open itself is synchronous and has no cancellation primitive in this wrapper; after open, cancellation is checked before attempting the nonblocking OS lock and again after lock/identity validation.
- [x] Confirm existing coverage includes root replacement rejection, regular gate creation, root-relative competing-process serialization, and injected opener/validation cancellation cleanup. The injected opener test does not establish cancellation of a blocked native `NtCreateFile` call.
- [x] Review conclusion: no deterministic source-level deadlock was established. The reported stack's `0s` elapsed time remains consistent with the suite-wide timeout firing as this test began. Do not add an async goroutine wrapper around the native open: without a cancellable kernel operation that could leak a blocked goroutine and file/root handles.
- [ ] Obtain isolated Go 1.26.5 Windows results for `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` and `TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary`; if the former still hangs, capture its own timeout stack and elapsed time before changing native gate behavior.
- Validation: GitHub source review only. No local checkout, Windows runtime, Go 1.26.5 execution, or cross-build was available in this session. CI/Actions remain excluded.


### 2026-12-28 — Verify ambiguous recovery-lease publication failure contract

- [x] Re-read `TestRecoveryLeaseAcquireUsesInjectedDirectorySyncBoundary` and the `Acquire` publication sequence. The existing contract intentionally returns no lease when the post-publication directory sync fails, while retaining the visible marker: the sync result is ambiguous, so the store must fail closed rather than silently roll back ownership state.
- [x] Confirm the regression test requires explicit, externally verified stale-owner cleanup before that marker can be reclaimed. This is deliberate crash-safety behavior, not an orphan that may be automatically deleted or a safe case for Acquire to return a lease alongside an error.
- [x] Confirm the epoch sync-failure regression separately consumes the uncertain epoch and ensures the next acquisition advances to the next value instead of reusing it.
- [ ] Keep native Go 1.26.5 execution of the lease publication, epoch high-water, and Windows takeover regressions as an open validation gate; source inspection does not establish runtime success.
- Validation: existing test and production source reviewed on GitHub; no code changed and no test executed in this session. CI/Actions remain excluded.


### 2026-12-28 — Bind lease release authorization to an intact stale-cleanup audit

- [x] Re-read the release path: when the active marker is absent, a lease object may complete release only after finding a verified stale-cleanup audit bound to the exact original marker digest and operation identity.
- [x] Add `TestRecoveryLeaseReleaseRejectsTamperedStaleCleanupAudit`: acquire a lease, perform explicitly verified stale cleanup, alter the persisted audit's marker digest, and assert that the old lease's `Release` fails with the stale-epoch error instead of accepting the altered evidence.
- [ ] Run this regression together with `TestVerifiedStaleLeaseCleanupWaitsForInFlightReceiptPublication`, `TestMutationBatchRecoveryLeaseReleaseRejectsUnexpectedMissingMarker`, and the two Windows takeover/fencing regressions on Go 1.26.5.
- Validation: test added by source update only; it has not been executed in this environment. No claim of test success. CI/Actions remain excluded.


### 2026-12-28 — Reject ambiguous stale-cleanup audit JSON

- [x] Re-read the cleanup-audit reader and compare its decoder with the lease-marker decoder. The marker decoder rejects duplicate keys, unknown fields, and trailing JSON, but cleanup audits used permissive `json.Unmarshal`, which silently accepts duplicate keys and unknown fields.
- [x] Add a dedicated strict cleanup-audit decoder. It rejects duplicate keys (including case-insensitive aliases accepted by encoding/json), non-object roots, trailing JSON, and unknown fields before returning audit evidence.
- [x] Route stale-cleanup audit verification through the strict decoder; malformed evidence now fails closed rather than being interpreted using encoding/json's last-key-wins behavior.
- [x] Add focused regressions for valid audit JSON, duplicate keys, case-insensitive duplicate aliases, unknown fields, and trailing JSON in the existing consolidated `host_argument_test.go`.
- [ ] Execute the focused decoder and stale-cleanup release regressions under Go 1.26.5, followed by the relevant lease tests and full package suite. This environment has no repository checkout and cannot run the required native Windows validation.
- Validation: source and test changes committed directly to `main`; no local Bash test was run. CI/Actions remain excluded.


### 2026-12-28 — Record Windows Recovery Lease Release timeout after publisher-error regression

- [x] Record the user-reported `go test ./... -json -timeout=300s` result: exit 1 after the five-minute package timeout, with `TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError` as the only reported active test.
- [x] Trace the supplied stack to `lease.Release()` -> `removeRecoveryEntryAtRoot` -> deferred `dir.Close()` -> Windows `CloseHandle` at `host_argument_transaction_recovery_lease_marker_root_windows.go:77`. The publisher callback and its injected error assertions occur before the deferred Release, so the evidence localizes the stall to cleanup after publication-error propagation, not to the publisher callback.
- [x] Inspect the Windows removal implementation: it opens a read-only child handle, verifies exact bytes and identity, reopens the same entry with DELETE access, marks that handle for deletion, closes the child handle, then returns through the directory-handle close defer. The stack alone does not establish whether the kernel close is blocked by pending deletion, a filesystem/filter driver, or another Windows handle interaction.
- [ ] Re-run `go test . -run '^TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError$' -count=1 -v -timeout=45s` on Go 1.26.5 Windows with an outer command timeout above 60 seconds, preserving the complete stack if it reproduces.
- [ ] Run the successful Windows root-relative marker removal regression `TestRecoveryLeaseMarkerRootReadAndRemove` independently. Do not use `TestRecoveryLeaseMarkerRootRemovalRejectsReplacedContents` as the unlink-path probe: it rejects changed bytes before reaching the delete operation and therefore cannot exercise the hanging successful-removal path. Then run the Release regression independently to distinguish low-level removal from lease lifecycle.
- [ ] Add narrowly scoped phase diagnostics or an injectable close boundary only after the isolated run confirms the exact blocking phase; do not weaken pinned-root deletion, skip closing handles, or change publisher error propagation as a speculative workaround.
- Validation: user-reported full-suite run failed by timeout; no local checkout or Windows runtime is available in the assistant execution container. No test pass is inferred. CI/Actions remain excluded.


### 2026-12-28 — Correct the Windows marker-removal isolation probe

- [x] Inspect the existing positive-path regression `TestRecoveryLeaseMarkerRootReadAndRemove`: it writes a marker, reads it, calls `removeRecoveryEntryAtRoot` with matching bytes, and verifies the entry is absent. This is the correct isolated probe for the successful unlink path.
- [x] Correct the prior diagnostic recommendation: `TestRecoveryLeaseMarkerRootRemovalRejectsReplacedContents` intentionally supplies mismatching expected bytes and returns before opening the DELETE handle or calling `NtSetInformationFile`; it cannot reproduce a hang at the directory-handle close after successful deletion.
- [ ] Run `go test . -run '^TestRecoveryLeaseMarkerRootReadAndRemove$' -count=1 -v -timeout=45s` on Go 1.26.5 Windows. If it times out at the same directory CloseHandle, the problem is in the low-level successful removal path and not specific to Lease.Release.
- [ ] If the positive low-level removal test passes, run `go test . -run '^TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError$' -count=1 -v -timeout=45s` and compare the Release path. Keep the outer shell/reply timeout above 60 seconds so the Go timeout stack is preserved.
- Validation: source/test inspection only; no local checkout or Windows runtime is available here. No tests executed. CI/Actions remain excluded.


### 2026-12-28 — Confirm the Go 1.26.5 Windows close boundary

- [x] Inspect the Go 1.26.5 Windows runtime source used by the reported toolchain. `internal/poll.(*FD).Close` decrements the descriptor reference and waits for destruction; `FD.destroy` unregisters the poller and calls `syscall.CloseHandle` for ordinary file handles. This is consistent with the supplied stack and confirms the observed block is inside the native handle-close call, not in the lease mutex, marker read, or Go file I/O path.
- [x] Re-check `removeRecoveryEntryAtRoot`: the read handle is explicitly closed before the delete-capable handle is opened; the delete-capable child handle is explicitly closed after the synchronous `NtSetInformationFile(FileDispositionInformation)` call; only then does the deferred parent directory handle close run. The source uses a synchronous child handle and validates the NTSTATUS/IO_STATUS_BLOCK, but source inspection cannot establish why the filesystem blocks while closing the parent handle.
- [ ] Use the positive-path test `TestRecoveryLeaseMarkerRootReadAndRemove` as the first Windows isolation run, then compare with `TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError`. If the positive-path test reproduces, add phase-level test instrumentation around directory open, child open/read/close, disposition call, delete-handle close, and parent close before changing production behavior.
- Validation: Go 1.26.5 runtime source and repository source inspected remotely; no project tests executed because this environment has no checkout or Windows runtime. No production change is justified yet. CI/Actions remain excluded.


### 2026-12-28 — Review Go os.File wrapping of native Windows directory handles

- [x] Trace the directory-handle construction in `openHostArgumentTransactionStoreDirectoryPlatform`: `CreateFile` returns a synchronous directory handle, `os.NewFile` wraps it, metadata and reparse-point checks run, and callers later pass `dir.Fd()` as `OBJECT_ATTRIBUTES.RootDirectory` to synchronous `NtCreateFile` calls.
- [x] Compare with Go 1.26.5 Windows `os.File.Fd` and `internal/poll.FD.Close/destroy`: `Fd` disassociates the handle from IOCP before exposing it; Close waits for FD destruction, which ultimately invokes `CloseHandle`. No project-owned asynchronous operation or outstanding read on the parent directory handle is apparent in the inspected removal path.
- [x] This reduces (but does not eliminate) the likelihood that an outstanding Go file-I/O operation is keeping the parent directory descriptor alive. It does not explain a native `CloseHandle` stall, and it is not sufficient evidence to change the handle wrapper or bypass `os.File.Close`.
- [ ] On the affected Windows host, run `TestRecoveryLeaseMarkerRootReadAndRemove` first. If it reproduces, instrument only the test path with phase logs immediately before/after directory open, child read close, DELETE-handle open, `NtSetInformationFile`, DELETE-handle close, and parent close. Capture whether the native call returns and whether the child entry is absent before the parent close.
- Validation: remote source review only; no Go tests executed. No production changes. CI/Actions excluded.


### 2026-12-28 — Corrected Windows os.File runtime interpretation

- [x] Inspect Go 1.26.5 `internal/syscall/windows.IsNonblock`: it queries `FileModeInformation` with `NtQueryInformationFile` and classifies handles carrying synchronous-I/O mode bits as blocking.
- [x] The project's directory `CreateFile` flags do not include `FILE_FLAG_OVERLAPPED`, and the native child opens explicitly request `FILE_SYNCHRONOUS_IO_NONALERT`. Therefore `os.NewFile` wraps these as blocking handles; subsequent `dir.Fd()` does not disassociate an IOCP association because the descriptor is not pollable/overlapped. Correct the earlier shorthand that implied this path necessarily disassociates IOCP.
- [x] Go's `os.NewFile` does perform the `IsNonblock` query during wrapping, but that occurs immediately after handle creation, before this path issues child operations. The supplied hang stack is later in `CloseHandle`; there is no evidence that the initial mode query is the reported blocking point.
- [ ] Keep the next experiment unchanged: run the positive-path `TestRecoveryLeaseMarkerRootReadAndRemove` on the affected Windows host; if it reproduces, collect phase logs around the native operations before making a production change.
- Validation: Go 1.26.5 source inspection and repository source inspection only; no project tests executed. No production changes. CI/Actions excluded.


### 2026-12-28 — Cross-path check of Windows pinned-directory close

- [x] Confirm the pinned root is opened by `CreateFile` with read-attributes, synchronize, list-directory, and add-file access, shared read/write/delete, and backup-semantics plus open-reparse-point flags. It is then checked for directory type, captured identity, and non-reparse status.
- [x] Compare the marker removal path with independent Windows code paths: `cleanupRecoveryTempsAtRootWithEnumerationHook`, `cleanupHostArgumentTransactionStoreOrphanTemps`, marker reads, marker publication, and directory sync all open the same pinned-root abstraction and close the resulting `os.File` handle. The temp cleanup and staging cleanup paths also perform child unlink operations before closing the root handle.
- [x] This indicates the observed parent-directory `CloseHandle` stall may be a shared pinned-directory-handle lifecycle issue rather than unique to marker removal. It is not proof: these paths may differ in filesystem state, access pattern, or whether the directory contains pending-delete entries.
- [x] The shared close path means a useful discriminating experiment should compare: (1) open/validate/close an otherwise idle pinned directory; (2) open/read/close a child then close the directory; (3) open DELETE child, mark delete, close child, then close directory. Keep each case in an isolated temporary directory and log before/after each close. This can be implemented as Windows-only tests using the existing helpers, without weakening production behavior.
- [ ] Do not change production handle flags or replace `os.File.Close` until the above cases run on the affected Windows filesystem. In particular, do not remove the parent close or ignore close errors.
- Validation: source inspection only; no Go tests executed. CI/Actions excluded.


### 2026-12-28 — Add isolated Windows pinned-directory close probes

- [x] Added Windows-only `TestWindowsPinnedDirectoryCloseStages` in the existing Windows platform test file, with three independent subtests: idle directory open/close; child open/read/close followed by parent close; and DELETE child open/disposition/close followed by parent close.
- [x] Each operation emits a `t.Log` stage marker. Run with `-v` and a bounded Go timeout to identify the last completed native-handle boundary if the affected host stalls.
- [x] The delete case verifies the child pathname is absent after the DELETE handle closes and before the parent directory close, separating namespace completion from the final parent-handle close.
- [ ] Execute on the affected Windows host before changing production handle behavior. Suggested command: `go test . -run '^TestWindowsPinnedDirectoryCloseStages$' -count=1 -v -timeout=60s`; keep the outer command timeout above 75 seconds so the Go timeout stack is retained.
- Validation: source edit only; no Windows runtime available in this environment. No Go tests claimed. CI/Actions excluded.


### 2026-12-28 — Avoid redundant Windows receipt-directory handle close after no-op sync

- [x] Triage the new Windows timeout in `TestMutationBatchReconcilesInOrderAndPersistsEachReceipt`: the stack reaches `FileHostArgumentTransactionMutationReceiptStore.Save -> syncRoot -> syncHostArgumentTransactionStoreDirectory -> dir.Close -> CloseHandle`.
- [x] Confirm Windows reports receipt directory-entry sync as unsupported and `syncWALSnapshotDirectory` is a no-op on `!unix`. The previous receipt `syncRoot` path nevertheless opened a verified directory handle solely to run that no-op and immediately close the handle.
- [x] Change the default receipt `syncRoot` path to skip this redundant open/close when `DirectorySyncSupported()` is false. The Save call sites reach this boundary only after journal reading/validation or publication through the verified pinned-directory path. Explicit injected `syncDirectory` callbacks retain their existing root-validation and error-propagation behavior; platforms with real directory sync retain the platform implementation.
- [x] Existing tests already cover observable injected sync failures, retry after ambiguous publication, directory-sync capability reporting, removed roots, and replacement directories. These paths were reviewed as regression coverage; they were not executed in this environment.
- [ ] Run the focused Windows regression first: `go test . -run '^(TestMutationBatchReconcilesInOrderAndPersistsEachReceipt|TestFileMutationReceiptStoreDirectorySyncCapabilityMatchesPlatformImplementation|TestFileMutationReceiptStoreReportsRemovedDirectory|TestFileMutationReceiptStoreRejectsBackingPathReplacedByFile|TestFileMutationReceiptStoreRejectsBackingDirectoryReplacedByDirectory)$' -count=1 -v -timeout=90s`. Then run the previously added `TestWindowsPinnedDirectoryCloseStages` separately to continue diagnosing the broader CloseHandle issue.
- Validation: remote source change and test-coverage review only. No Go tests executed; Windows runtime is unavailable in this environment. CI/Actions excluded.


### 2026-12-28 — Isolate Windows recovery-epoch child-handle close

- [x] Triage `TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion`: the new stack no longer points at receipt-directory sync. It stops in `readRecoveryEpochFileAtRecoveryRoot` at the deferred `file.Close()`, after the epoch file has been opened relative to the pinned recovery root, metadata-validated, and read.
- [x] Confirm the Windows epoch reader closes the child epoch file before the deferred parent directory handle. The reported stack identifies the child file's `CloseHandle`, not the receipt store's directory-sync path. The earlier receipt sync optimization therefore does not address this independent close boundary.
- [x] Extend `TestWindowsPinnedDirectoryCloseStages` with `read-recovery-epoch-through-pinned-root`, which writes a valid eight-byte epoch counter and invokes the exact production Windows reader. This complements the generic child-read/parent-close probe and isolates the epoch reader's complete open/validate/read/child-close/parent-close sequence.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root$' -count=1 -v -timeout=60s` on the affected Windows host. Compare with the existing `read-child-then-close-directory` subtest and capture the final stage.
- [ ] If the epoch-reader probe hangs, collect a second stack and filesystem/antivirus context before changing handle access flags or replacing `os.File.Close`. Do not skip closing the epoch handle: that would leak handles and weaken lifecycle guarantees.
- Validation: remote source inspection and Windows-only test addition; no Go tests executed here. CI/Actions excluded.


## 2026-12-28 — Record atomic host-boundary fencing regression pass

- [x] Record the user-reported Bash result under Go 1.26.5 Windows: `go test . -run '^TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary$' -count=1 -v -timeout=60s` passed with exit 0.
- [x] User-reported independent predecessor-lease test passed (exit 0): `go test . -run '^TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover$' -count=1 -v -timeout=60s`.

## 2026-12-28 — Record combined stale-owner fencing regressions pass

- [x] User-reported Go 1.26.5 Windows Bash result: `go test . -run '^(TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary|TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover)$' -count=1 -v -timeout=120s` passed (exit 0).
- [x] Both stale-owner regressions pass together in one package process, covering atomic Host-boundary fencing and predecessor lease rejection after takeover.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root$' -count=1 -v -timeout=60s` on the affected Windows host; capture the final `stage:` log.
- [ ] Re-run the full suite only after confirming local branch/worktree state and arranging an outer Bash timeout longer than the Go test timeout.
- Validation: user-reported local Bash test passed (exit 0); no test was run in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Propagate Windows Recovery Epoch close errors

- [x] Review the Windows Recovery Epoch reader against adjacent pinned-root readers and find that its two deferred `Close()` calls silently discarded errors.
- [x] Change the reader to use named return values and join child-file and parent-directory close failures into the returned error, preserving the child-before-parent close order and existing bounded read/identity checks.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root$' -count=1 -v -timeout=60s` on Go 1.26.5 Windows. This diagnostic is still needed to determine whether native `CloseHandle` blocks; propagating returned close errors does not fix or explain a blocking close.
- [ ] Run the focused Recovery Epoch reader, recovery lease reopen/retry, and Windows package regressions after the close-stage probe.
- Validation: source change committed; no Bash tests executed in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Propagate Unix epoch and receipt journal close errors

- [x] Review portable Unix Recovery Epoch and Receipt Journal readers after the Windows close-error hardening; both silently discarded file close failures, and the epoch reader also discarded pinned-root directory close failures.
- [x] Update the Unix Recovery Epoch reader to join file and directory close failures into its named return error while preserving descriptor-relative `openat`, `O_NOFOLLOW`, `O_NONBLOCK`, regular-file validation, and the nine-byte read bound.
- [x] Update the portable Unix Receipt Journal reader to join file close failures into its named return error while preserving `O_NOFOLLOW`, `O_NONBLOCK`, regular-file validation, and frame validation.
- [ ] Run Unix reader tests and cross-builds for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris with Go 1.26.5; no runtime or cross-build validation was available in the assistant environment.
- [ ] Run the Windows pinned-root close probe to determine whether the reported native `CloseHandle` block reproduces after the close-error propagation change.
- Validation: source changes committed; no Bash tests executed in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Complete close-error propagation across pinned Unix readers

- [x] Continue the Unix descriptor-reader audit: the transaction-store reader silently discarded both child-file and pinned-directory close failures; the Recovery Lease Marker root reader discarded its pinned-directory close failure; the descriptor-relative marker publisher discarded its pinned-directory close failure.
- [x] Join those close failures into named return errors with `errors.Join`, preserving existing read, validation, publication, and sync errors. The transaction-store reader retains child-before-parent close order.
- [ ] Run the portable Unix reader and recovery-marker regression suites and the seven-target Go 1.26.5 cross-build matrix; execution remains pending in the user's environment.
- Validation: source changes committed directly to `main`; no Bash tests or cross-builds executed in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Extend close-error handling to Linux readers and Unix marker removal

- [x] Audit Linux-specific Receipt Journal and Recovery Epoch readers; both still discarded child-file close errors despite the portable Unix equivalents being hardened.
- [x] Join Linux child-file close failures into returned errors while preserving `O_NOFOLLOW`, `O_NONBLOCK`, regular-file checks, frame validation, and the nine-byte epoch read bound.
- [x] Audit descriptor-relative Unix Recovery Lease Marker removal; it reported child descriptor errors but discarded the pinned root directory close failure. Join that failure into the removal result without changing unlink ordering or identity checks.
- [ ] Run Linux and portable Unix reader/marker regression tests under Go 1.26.5, then execute the AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris cross-build matrix.
- [ ] Run the Windows pinned-root Recovery Epoch close probe; this remains independent and unverified.
- Validation: three source changes committed directly to `main`; no local Bash tests or cross-builds executed in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Finish Linux Recovery Lease Marker reader/publisher close handling

- [x] Audit Linux-specific marker operations after the cross-platform reader changes. The pathname marker reader discarded its file close error; the pinned-root marker reader discarded both child-file and directory close errors; the publisher discarded directory close errors and deferred temp-file close failures on early exits.
- [x] Join close failures into named return errors for both Linux marker readers and the publisher. Track whether the temp file has already been explicitly closed so the deferred cleanup does not treat a second `Close` as a new failure; preserve the original explicit close error when it occurs.
- [x] Also harden the standalone Linux recovery-epoch counter reader to propagate its file close error.
- [ ] Run Linux marker/epoch/receipt regression tests and the full package suite under Go 1.26.5; no test execution occurred in the assistant environment.
- [ ] Run the Windows pinned-root epoch close probe and the seven supported Unix cross-builds; both remain pending.
- Validation: four Linux production files updated and verified on remote `main`; CI/Actions excluded.


## 2026-12-28 — Reassess Recovery Epoch close stall and Linux marker publisher cleanup

- [x] Reconfirm the active remote development ref is `main` at `23ac86a93715a984e2c3c1d2a646a1e82bc727db`; no other branch was selected or modified.
- [x] Inspect the Windows pinned-root Recovery Epoch reader after the reported full-suite timeout. Its child-file and parent-directory `Close()` failures are now joined into the returned error, but the calls remain synchronous; error propagation cannot resolve a `CloseHandle` that itself blocks. Keep the isolated `TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root` probe as a required diagnostic, and do not claim the timeout is fixed without its Windows Bash result.
- [x] Reinspect the Linux root-relative Recovery Lease Marker publisher: the temp file is synced and explicitly closed before no-replace `linkat`; deferred cleanup closes the temp file on early exits and joins close errors, then closes the pinned directory. Existing publication ordering and owner-preservation behavior remain unchanged.
- [x] Confirm the marker publisher's existing regression coverage remains consolidated in `host_argument_test.go`; no per-case test file was added.
- [ ] Obtain the isolated Windows Recovery Epoch close-stage result, then rerun the named reopen/retry regression and full Go 1.26.5 suite with an outer Bash timeout longer than the Go test timeout. The stale-owner pair passing does not cover this close-stage failure.
- [ ] Run the Linux/portable Unix reader and marker regressions plus the seven-target Unix cross-build matrix; source inspection is not a substitute for execution.
- Validation: remote source review only. No Bash test, cross-build, or local worktree inspection was available in this assistant environment; no test is marked passed from this review. CI/Actions remain intentionally excluded.


## 2026-12-28 — Reconcile reported receipt retry test with remote main

- [x] Recheck the latest remote `main` ref (`3210aa32a09572e945b0ad39fdb40dc41e3f126c`) before further edits; repository default branch and active branch remain `main`.
- [x] Inspect the complete remote `host_argument_test.go` and receipt-store implementation around directory-sync retry. Remote main contains `TestFileMutationReceiptStoreReopenResyncsPublishedReceiptAfterDirectorySyncFailure` and the idempotent `Save` path calls `syncRoot()` when the already-published receipt exactly matches.
- [x] The user-reported test name `TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion` is not present in the current remote main test source. Do not infer that the local failure has been fixed or that the test is obsolete: the earlier timed-out pull left the user's actual local branch/worktree status unverified, and the reported test may exist in local-only changes or a different checkout state.
- [ ] Before changing the receipt retry implementation or synchronizing code, obtain the user's current Bash `git status --short --branch`, `git rev-parse HEAD`, and the exact test source/result. Preserve any local modifications; do not reset, clean, or overwrite them.
- [ ] Once local/remote provenance is reconciled, inspect whether the reported recovery-lease-fenced retry path uses the same receipt store instance, a reopened store, or a different wrapper; verify the journal remains contiguous and exactly one version is published after sync retry.
- Validation: remote source inspection only. No Bash test was executed and no runtime result is inferred. CI/Actions remain excluded.


## 2026-12-28 — Correct receipt retry test inventory and narrow Windows close diagnosis

- [x] Correct the previous iteration's test-inventory statement: the current remote `main` does contain `TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion` in `host_argument_test.go` (around line 17603). The earlier claim that this test was absent was an inspection error; do not use that claim to explain the user's timeout.
- [x] Re-read the complete regression. It publishes Applying, injects a post-publication directory-sync failure for Applied, verifies the frame through a newly opened store, retries through the reopened store under the same live lease, and asserts the journal versions are exactly `[1 2]` plus a final successful reopen/load.
- [x] Re-read the Windows epoch reader and the Windows pinned-directory stage probe. The reader opens the pinned root, opens the child relative to it, reads at most nine bytes, then closes the child and parent via deferred `os.File.Close`; close errors are joined, but a synchronous close that does not return remains outside error handling.
- [x] The existing Windows probe separates idle directory close, child-read then child/parent close, production epoch-reader close path, and child-delete then parent close. Its logs can identify the last completed stage when run with `-v`.
- [ ] Obtain the exact Windows Bash output for `go test . -run '^TestWindowsPinnedDirectoryCloseStages$' -count=1 -v -timeout=60s`. Do not alter handle flags, close order, or replace the pinned-root reader speculatively before this stage evidence is available.
- [ ] Then rerun `go test . -run '^TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion$' -count=1 -v -timeout=120s`, followed by the full package suite with an outer Bash timeout longer than the Go timeout.
- Validation: remote source inspection only; no Bash tests or cross-builds executed. CI/Actions remain excluded.


## 2026-12-28 — Add stage-level callbacks to the Windows Recovery Epoch close probe

- [x] Keep the public/internal production entry point `readRecoveryEpochFileAtRecoveryRoot` behavior unchanged: it delegates to a private helper with both close callbacks bound to `os.File.Close`.
- [x] Extract the existing reader body into `readRecoveryEpochFileAtRecoveryRootWithClose`. It rejects missing close callbacks, preserves pinned-directory and relative-child opens, preserves the 9-byte read limit, joins close errors, and retains LIFO close order (child file first, parent directory second).
- [x] Upgrade the Windows `read-recovery-epoch-through-pinned-root` probe to log immediately before and after each real production close callback. The final log now distinguishes a child-handle close stall from a parent-directory close stall.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages$' -count=1 -v -timeout=60s` on the affected Windows Git Bash host and capture the last stage log.
- [ ] Run the focused receipt retry regression and then the full Go test suite after the Windows probe result is known.
- Validation: inspected the exact GitHub commit diffs and verified only the intended reader and Windows test files changed in these two code commits. No local Bash execution or Windows runtime validation is available in this session; do not mark the new probe as passed. CI/Actions remain excluded.


## 2026-12-28 — Verify Windows Recovery Epoch close-error aggregation

- [x] Add `TestWindowsRecoveryEpochReaderCloseErrors` alongside the existing Windows platform tests. It exercises the extracted reader with real file/directory handles and injected close errors, asserts both errors remain discoverable through `errors.Is`, and verifies strict child-before-parent close order.
- [x] Verify that the helper rejects a missing close callback before opening handles.
- [x] Correct import ordering and keep the stage-probe documentation attached to `TestWindowsPinnedDirectoryCloseStages` rather than the new test.
- [ ] Run `go test . -run '^(TestWindowsRecoveryEpochReaderCloseErrors|TestWindowsPinnedDirectoryCloseStages)$' -count=1 -v -timeout=90s` on Windows Git Bash. Then rerun the focused receipt retry regression and full package suite.
- Validation: reviewed the GitHub diffs for the test addition and tidy-up; no local Bash, gofmt, Windows runtime, or cross-build execution was available. Do not treat source inspection as a passing test. CI/Actions remain excluded.


## 2026-12-28 — Complete symmetric close-callback validation and retry local checkout

- [x] Extend `TestWindowsRecoveryEpochReaderCloseErrors` to reject both missing close callbacks (file and directory), covering the symmetric guard paths.
- [x] Verify the new test-only commit changes only `host_argument_platform_windows_test.go`.
- [ ] Execute the Windows close-stage and close-error tests on the affected Windows Git Bash host; the result is still required before changing native handle flags or close behavior.
- [ ] Rerun the focused receipt retry test and full Go suite after Windows diagnosis.
- Validation attempt: the available Linux shell reports Go 1.23.2, but an isolated shallow clone failed because this execution environment cannot resolve `github.com`. No local repository checkout was created, no Go tests were run, and no local user worktree was touched. GitHub remote inspection confirms `main` at `dacbdafabdae93e6d570294111e59e574377218c`. CI/Actions remain excluded.


## 2026-12-28 — Cover Windows Recovery Epoch child-open failure cleanup

- [x] Extend `TestWindowsRecoveryEpochReaderCloseErrors` with a missing-child case. The Windows NTSTATUS translation maps object-name/path-not-found to `os.ErrNotExist`, so the test asserts the original open failure and injected parent-directory close failure are both preserved via `errors.Is`.
- [x] Assert the file close callback is not invoked when the child handle was never opened, while the parent directory close callback still runs exactly once.
- [x] Review `windowsTransactionStoreNTStatusError` and the relative `NtCreateFile` error path to ground the not-exist assertion in the implementation.
- [ ] Run `go test . -run '^TestWindowsRecoveryEpochReaderCloseErrors$' -count=1 -v -timeout=60s` on Windows, then the pinned-directory stage probe, receipt retry regression, and full suite.
- Validation: remote diff/source inspection only. No local test or gofmt execution is available in this session; this test remains unverified until run on Windows. CI/Actions remain excluded.

## 2026-12-28 — Resume iteration and reconcile remote main with available Bash environment

- [x] Recheck the remote branch search for the repository: the matching development branch is `main`; no branch was created, switched, or modified during this inspection.
- [x] Recheck recent commits. Remote `main` is at `30113a453c6169d5fc0954dd79fb3bf8e72bcbcd` (`docs: record Windows epoch open cleanup coverage`), following the Windows Recovery Epoch child-open cleanup regression commit `edc98e634790604f9a9af9b45d6c86c1dbaef166`.
- [x] Re-read the active task ledger and the latest implementation notes. P001 remains the highest-priority active task; P002/P003/P004 remain implemented but not runtime-accepted.
- [x] Reinspect the Unix Recovery Epoch reader and its consolidated test file. Confirmed pinned-root identity validation, descriptor-relative `Openat`, `O_NOFOLLOW|O_NONBLOCK`, regular-file validation, a nine-byte read cap, and FIFO/symlink/boundary regression cases. This is source review, not execution evidence.
- [x] Reinspect the Unix Recovery Lease Marker removal path. Confirmed descriptor-relative opens and `Unlinkat`, plus the documented final same-name replacement window between identity recheck and unlink.
- [x] Reinspect the Windows Recovery Epoch reader and its close-error helper. Confirmed child-before-parent close order, joined close errors, callback validation, and the missing-child cleanup regression in the latest commit.
- [ ] Obtain the user's actual local `git status --short --branch` and `git rev-parse HEAD` after the earlier timed-out pull. The available execution container is at `/`, has no checkout of this repository, and therefore cannot establish the user's local worktree state.
- [ ] Run project tests and cross-builds under Go 1.26. The available Bash environment reports `go1.23.2 linux/amd64`, while `go.mod` requires Go 1.26; do not run or report project tests as valid under this incompatible toolchain.
- [ ] Continue P001 by reconciling the user's Go 1.26.5 Windows Git Bash checkout and collecting the exact targeted test output for the Windows close-stage probe, close-error regression, receipt retry regression, and full suite. Then continue the independent Unix runtime/cross-build acceptance for P002/P003/P004.
- Validation: Bash environment inspection confirmed no repository checkout and Go 1.23.2. Remote GitHub source/commit inspection only; no project test, gofmt, or cross-build was executed. No production source change is claimed. CI/Actions were not inspected.


## 2026-12-28 — Reject non-regular Unix recovery markers before reading

- [x] Reinspect the Unix direct marker reader, pinned-root marker reader, and pinned-root removal path after reviewing their special-file protections.
- [x] Found a validation-order defect: each path opened with `O_NONBLOCK` but performed a bounded read before checking the opened descriptor's file type. Although this prevents the usual FIFO open hang, it can still issue a read against a non-regular device before rejecting it.
- [x] Reorder all three paths to stat and validate the opened descriptor as a regular file (and, where applicable, the expected inode) before reading any bytes.
- [x] Preserve explicit file-close error propagation on every early return, including descriptor-stat failure and non-regular/replaced entries; use `errors.Join` so a nil close error is not formatted as a spurious wrapped error.
- [x] Reuse the existing Unix marker tests for regular files, symlinks, FIFOs, size bounds, and removal identity checks; no test file was added.
- [ ] Run the direct marker reader, root-relative marker reader, removal, and publication regressions on Go 1.26.5 for the affected Unix targets; then run the Unix cross-build matrix and the Windows suite.
- Validation: source-only change review. No local checkout is available and the current Bash environment has Go 1.23.2, so no project tests, gofmt, or cross-build were executed. Do not mark P004 complete until runtime acceptance succeeds. CI/Actions were not inspected.


## 2026-12-28 — Reject Linux recovery FIFO before quarantine read

- [x] Reinspect the Linux-specific `removeRecoveryEntryAtRoot` implementation, distinct from the portable Unix implementation updated in the previous iteration.
- [x] Found the same validation-order issue in the Linux quarantine path: it called `io.ReadAll` immediately after `file.Stat`, and only afterward checked `Mode().IsRegular()`. The descriptor was opened with `O_NONBLOCK`, so FIFO open was nonblocking, but a read was still attempted before rejecting the special file.
- [x] Move the regular-file check directly after descriptor stat and before any content read. Reject non-regular entries without reading, while closing both the child file and pinned directory and preserving both close errors with `errors.Join`.
- [x] Keep the existing Linux stale-marker FIFO regression in `host_argument_platform_linux_test.go`; it already verifies that stale cleanup rejects and preserves a FIFO entry. No new test file was created.
- [ ] Run the Linux stale-marker FIFO, same-content replacement/quarantine, and marker reader regressions on Go 1.26.5, then the full suite and Unix cross-build matrix.
- Validation: source review and GitHub commit only. No local repository checkout is available in this Bash environment; Go 1.23.2 does not satisfy the repository's Go 1.26 requirement. No tests, gofmt, or cross-builds were executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve close failures in the portable receipt journal reader

- [x] Reinspect Linux, Unix, and fallback receipt journal readers alongside their existing tests.
- [x] Confirm Linux and supported Unix readers already use named return errors and join deferred file-close failures into the returned error.
- [x] Found that the portable fallback reader (build constraint !linux && !aix && !darwin && !dragonfly && !freebsd && !netbsd && !openbsd && !solaris) used a bare defer file.Close(), silently discarding close failures on successful reads and on earlier error returns.
- [x] Change the fallback reader to named return values and join a contextual close error using errors.Join, preserving the primary read/stat/identity error while making close failures observable.
- [x] Keep the existing portable regular-file and directory-rejection tests in the current test file; no test-file fragmentation.
- [ ] Run portable reader tests on Go 1.26.5 for Windows and at least one other fallback target, then run the receipt journal regression group and full suite.
- Validation: source inspection and remote commit only. No local project checkout is available in this Bash environment; installed Go is 1.23.2 while the module requires Go 1.26. No tests, gofmt, or cross-builds were executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve portable recovery epoch reader close failures

- [x] Extend the cross-platform close-error audit from receipt journals to the shared recovery epoch counter reader.
- [x] Found the non-Linux recovery epoch reader used a bare defer file.Close(), discarding close failures after a successful read and when an earlier validation/read error was returned.
- [x] Use named return values and errors.Join with a contextual close error, preserving the primary operation error.
- [x] Keep existing recovery epoch reader tests and platform-specific tests; no test-file fragmentation.
- [ ] Run recovery epoch reader regressions on Go 1.26.5 across Linux, Windows, and a supported Unix target; run relevant receipt/recovery tests and full suite.
- Validation: source inspection and remote commit only. No local project checkout is available in this Bash environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. No tests, gofmt, or cross-builds were executed. CI/Actions were not inspected.


## 2026-12-28 — Validate fallback recovery epoch entry names

- [x] Compare recovery epoch entry-name validation across Linux, Windows, supported Unix, and portable fallback readers.
- [x] Found the fallback reader joined the caller-supplied name to the root without applying the shared single-entry-name validator used by the other platform implementations. A traversal or absolute path could therefore escape the intended recovery root.
- [x] Apply validateHostArgumentTransactionStoreEntryName before root validation and pathname construction.
- [x] Add fallback-build-tagged regression coverage for empty, dot, dot-dot, parent traversal, absolute path, and valid regular-file reads.
- [ ] Run the fallback reader tests on Go 1.26.5 for an applicable fallback target, plus Linux/Windows/Unix recovery epoch suites and full tests.
- Validation: source inspection and remote commits only. No local project checkout is available in this Bash environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. Tests, gofmt, and cross-builds were not executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve fallback transaction-store reader close failures

- [x] Audit the compatibility transaction-store reader after the receipt journal and recovery epoch close-error fixes.
- [x] Found both the opened entry handle and pinned directory handle were closed with bare deferred Close calls, discarding close failures on success and on early error returns.
- [x] Convert the limited reader to named returns and join contextual file-close and directory-close errors; defer order preserves entry-before-directory close.
- [x] Add fallback-build-tagged tests for regular-file reads, invalid/escaping names, and directory rejection.
- [ ] Run fallback reader tests on a supported fallback target with Go 1.26.5; run reader regressions for Linux, Windows, Unix, and full suite.
- Validation: remote source review and commits only. No local checkout is available in this environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. No tests, gofmt, or cross-builds were executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve portable transaction-store directory close failures

- [x] Audit non-Linux/non-Windows transaction-store directory lifecycle across open, enumeration, portable publication, and directory-sync preparation.
- [x] Found identity-check error paths and the enumeration/publication/sync helpers discarded directory-handle Close failures.
- [x] Join close errors with the primary identity/stat/read errors; make publication and sync preparation abort if the validated directory handle cannot be closed cleanly.
- [x] Keep the documented pathname check-to-use limitation unchanged; this change improves error observability and does not claim to remove portable races.
- [ ] Run applicable Unix and fallback-target directory/store tests on Go 1.26.5, followed by the full suite.
- Validation: remote source review and commit only. No local project checkout is available in this environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. Tests, gofmt, and cross-builds were not executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve fallback recovery epoch temp cleanup failures

- [x] Audit portable Recovery Epoch publication and failure cleanup.
- [x] Found the fallback cleanup closure discarded temporary-file Close and Remove errors on chmod/write/sync failures; rename failure also discarded removal errors.
- [x] Track close/publication state and join contextual close/removal failures into the named return error without double-closing an already-closed handle.
- [x] Preserve the published epoch when directory sync fails, report the sync failure explicitly, and avoid treating a post-rename file as an unpublished temp.
- [x] Add fallback-build-tagged regression coverage injecting directory-sync failure and checking the published epoch bytes and absence of leftover temp files.
- [ ] Run applicable Unix and fallback-target Recovery Epoch writer/reader suites on Go 1.26.5, then the full suite.
- Validation: remote source review and commits only. No local project checkout is available in this environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. Tests, gofmt, and cross-builds were not executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve recovery gate acquisition close failures

- [x] Verify the Recovery Epoch increment call site: `Acquire` holds the per-operation cross-process recovery gate from before the current-owner check through epoch allocation and marker publication, so concurrent acquisitions for the same operation are serialized; the writer is not independently callable as a lease-store transaction.
- [x] Audit recovery-gate acquisition failure paths and found opened gate handles were closed with ignored errors after context cancellation, lock failure, and identity validation failure.
- [x] Join contextual gate-file close failures with the primary acquisition error on every post-open failure path, including cancellation while waiting for the OS lock.
- [x] Re-fetch and inspect the modified acquisition function; no ignored `_ = file.Close()` remains in that function.
- [ ] Run recovery lease/gate regression tests and the full suite on Go 1.26.5. Fault-injected close-error coverage remains desirable if a deterministic close seam can be added without broadening production API surface.
- Validation: remote source review and commits only. No local project checkout is available in this environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. Tests, gofmt, and cross-builds were not executed. CI/Actions were not inspected.
 -count=1 -v -timeout=120s` (exit 0).
- [x] User-reported Go 1.26.5 Windows isolated atomic-host-boundary fencing regression passed: `go test . -run '^TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary
- [ ] Run the isolated production Recovery Epoch reader close probe: `go test . -run '^TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root$' -count=1 -v -timeout=60s`; preserve the final stage log.
- [x] Harden the Windows Recovery Epoch reader's close-error handling: both child-file and parent-directory `Close()` failures are now joined into the returned error, matching adjacent pinned-root readers; close order remains child before parent.
- [x] Harden the Unix Recovery Epoch reader and portable Unix Receipt Journal reader to join child-file close failures into their returned errors; the Unix Epoch reader also reports pinned-root directory close failures. Child-before-parent close ordering and bounded reads are preserved.
- [x] Extend close-error propagation to the Unix transaction-store reader (child file and pinned directory), Recovery Lease Marker root reader (pinned directory), and descriptor-relative marker publisher (pinned directory).

## Active task ledger

| ID | Priority | Module | Status | Progress |
|---|---|---|---|---:|
| P001 | P1 | Local toolchain / Git validation | 部分解除阻塞 | 40% |
| P002 | P1 | Receipt Journal readers | 进行中 | 80% |
| P003 | P1 | Recovery Epoch reader | 进行中 | 80% |
| P004 | P1 | Recovery Lease Marker publish/read/removal | 进行中 | 91% |

- **P001 — Restore a verifiable local Go 1.26 Bash environment.** Goal: inspect the post-timeout local branch/worktree without overwriting user changes and execute project validation. Acceptance: local branch is confirmed as `main`; worktree ownership is understood; Go 1.26.5 is available; relevant tests and builds report real Bash exit codes. Go 1.26.5 is confirmed on the user's Windows host, but the local branch/worktree and full-suite result remain unreported. The assistant execution container is not a repository checkout and has Go 1.23.2 only.
- **P002 — Harden Receipt Journal reads on Unix.** Goal: reject symlink/special-file substitution without blocking while retaining bounded frame validation. Acceptance: Linux and portable Unix regular-file, symlink, FIFO, frame-boundary and corruption tests pass; Unix cross-builds pass. Implementation and regression tests are present; runtime validation remains outstanding.
- **P003 — Harden Recovery Epoch reads on Unix.** Goal: open the epoch entry relative to a verified directory descriptor, reject final-component symlinks and special files without blocking, and retain the nine-byte corruption-detection bound. Acceptance: regular-file, symlink, FIFO, nine-byte-bound and epoch high-water tests pass on supported Unix targets; cross-builds pass. Implementation and targeted regression tests are present; runtime validation remains outstanding.
- **P004 — Harden Recovery Lease Marker publication, reads, and removal on Unix.** Audit JSON is now decoded fail-closed: duplicate keys (including case-folded aliases), unknown fields, and trailing JSON are rejected; dedicated parser regressions added. Runtime acceptance remains outstanding. Goal: reject symlink and special-file substitution without blocking, retain the 64 KiB size cap, use pinned-root operations where the target API supports them, and preserve no-replace publication semantics. Acceptance: direct/root-relative publish, read, and removal tests cover regular files, symlinks, FIFOs, size bounds, same-content entry replacement, root replacement, and existing-final-name collisions; full Windows suite and Unix cross-builds pass. Darwin, DragonFly, FreeBSD, NetBSD, and OpenBSD use descriptor-relative `Linkat` publication. AIX and Solaris do not expose `Linkat` in `x/sys/unix v0.28.0`, so their publication remains on the existing path-based no-replace fallback; this is an explicit platform security limitation, not equivalent root-replacement protection. Unix removal still has a final same-name race between identity recheck and `unlinkat`; runtime validation remains outstanding.

Progress snapshot: 4 active tasks; 0 completed, 4 in progress; mean task progress 72.5%; most recent implementation iteration 2026-12-28. Progress is implementation-stage only; no task is marked complete until runtime acceptance tests pass.

## 2026-12-28 — Reconcile stale lease Release assertion with fencing contract

- [x] Record user-reported `go test ./... -json -timeout=300s` result: exit 1 after the 5-minute package timeout. `TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary` expected `owner1.Release()` to succeed after epoch 2 had superseded epoch 1, but production correctly returned `ErrHostArgumentTransactionMutationReceiptStaleEpoch`.
- [x] Cross-check `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover`, which already requires the predecessor's `Release()` to return the same stale-epoch error while preserving the successor marker. Updated the earlier atomic-host-boundary test to assert the same contract; no production fencing behavior was weakened.
- [x] User-reported Windows Go 1.26.5 Bash result: `go test . -run '^TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary$' -count=1 -v -timeout=60s` passed (exit 0).
- [ ] Re-run the full package suite with a test timeout comfortably above 5 minutes and an outer command timeout that also exceeds it. The user's command wrapper previously reported its own timeout at 5m15s, so a longer Go `-timeout` alone will not help unless the outer execution limit is raised too.
- [x] Review the Windows recovery-gate open path and the existing cancellation regressions. The production opener performs synchronous `NtCreateFile` before the caller's post-open context check; the cancellation-during-open test exercises a deliberately blocked injected opener, not a blocked native filesystem syscall. The reported stack identifies the syscall active at the package alarm, but because the test had just started (`0s`) it does not prove the native open itself hung. Do not alter gate semantics until the second test is run alone with a dedicated timeout and its own elapsed-time/stack evidence.
- Validation: test assertion change committed as `6670fe9`; no test execution occurred in the assistant environment.

## 2026-12-28 — Make Recovery Lease Marker publication platform-API aware

- [x] Audit the complete marker lifecycle after the read/remove hardening. Publication still used `publishRecoveryLeaseMarkerAtRootWithOps` with joined pathnames on every non-Linux/non-Windows Unix target, so the root could be replaced between validation and link creation.
- [x] Add a descriptor-relative Unix publisher for Darwin, DragonFly, FreeBSD, NetBSD, and OpenBSD. It opens and verifies the root directory, creates the private temp entry with `openat(O_CREAT|O_EXCL|O_NOFOLLOW)`, writes and syncs the inode, publishes with no-replace `Linkat`, unlinks the private name relative to the same directory descriptor, and syncs the directory when the platform reports support.
- [x] Narrow the `Linkat` implementation build constraint to the five targets that actually expose `unix.Linkat` in `golang.org/x/sys v0.28.0`.
- [x] Add an AIX/Solaris-specific publisher that retains the existing no-replace path-based fallback. Source inspection found `Openat` and `Unlinkat` declarations but no `Linkat` wrapper for AIX or Solaris in this dependency version; do not make unsupported API calls or claim equivalent root-path race protection on these two targets.
- [x] Add regression tests for successful publication, temp-name cleanup, existing final-name no-replace behavior, and rejection of a replaced root identity.
- [ ] Execute the marker publish/read/remove regressions, full Windows suite, and the seven-target Unix cross-build matrix under Go 1.26.5. The user's last reported command only confirmed `go version`; no project test result has been supplied for these commits.
- Security boundary: descriptor-relative publication is implemented only where `Linkat` is available. AIX/Solaris retain a documented pathname fallback. Descriptor-relative removal still has a final same-name replacement window before `unlinkat`. CI/Actions were not inspected.

## 2026-12-28 — Pin the Unix Recovery Lease Marker root during removals

- [x] Audit the removal path separately from the root-relative reader. The existing `removeRecoveryEntryAtRoot` lived in the generic `!linux && !windows` fallback and used joined pathnames plus `os.Remove`, so Unix root-path replacement could redirect the final unlink despite the newly pinned read path.
- [x] Narrow `host_argument_transaction_recovery_lease_marker_root_fallback.go` to non-Linux/non-Windows/non-listed-Unix targets.
- [x] Add `host_argument_transaction_recovery_lease_marker_remove_unix.go`. It opens and identity-checks the root directory, uses `openat` with `O_NOFOLLOW|O_NONBLOCK` to inspect the entry, verifies inode identity and exact bounded contents, revalidates the root pathname, reopens the entry relative to the pinned directory, and unlinks through `unlinkat`.
- [x] Add deterministic tests for a root replacement after the initial metadata check and a same-content entry replacement. The root replacement must not redirect deletion into the replacement directory; the same-content replacement must not be mistaken for the originally inspected inode.
- [x] Inspect `golang.org/x/sys v0.28.0` Unix syscall declarations: `Openat` and `Unlinkat` are declared for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris. This is source/API inspection only, not cross-compilation.
- [ ] Run the new removal regressions and the complete Unix reader/epoch/receipt test matrix with Go 1.26.5; run the full Windows suite and Unix cross-builds. No tests were executed by the assistant in this iteration.
- Security boundary: descriptor-relative `unlinkat` prevents root pathname replacement from redirecting the operation. A final same-name replacement can still race between the last identity check and `unlinkat`; this fallback therefore retains the trusted, owner-controlled recovery-directory assumption and does not claim an atomic inode-bound unlink. CI/Actions were not inspected.

## 2026-12-28 — Pin the Unix Recovery Lease Marker root during reads

- [x] Inspect the portable `readRecoveryLeaseMarkerAtRoot` path: it validated the root pathname and then reopened the marker by a joined pathname, leaving a root-directory replacement window between validation and entry open.
- [x] Remove the generic pathname-based root-read implementation from `host_argument_transaction_recovery_lease_marker_root_fallback.go` while retaining its portable removal fallback.
- [x] Add `host_argument_transaction_recovery_lease_marker_root_unix.go`: open the store directory, compare the opened directory identity to the expected root, then use `unix.Openat(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; reject non-regular files and retain the 64 KiB bound.
- [x] Preserve the pathname-based root-reader fallback for JS/WASI and other non-Linux/non-Windows/non-Unix targets in `host_argument_transaction_recovery_lease_marker_root_other.go`; the Unix split must not leave those build targets without an implementation.
- [x] Extend the existing Unix marker reader test file with root-relative regular-file, symlink, and FIFO cases; keep tests consolidated within the same module test file.
- [ ] Validate direct and root-relative marker tests on Go 1.26.5 for supported Unix targets and run the full Windows suite. No tests were executed by the assistant in this iteration.
- Verification boundary: implementation and regression tests are committed; compile/runtime success remains unverified. CI/Actions were not inspected.

## 2026-12-28 — Harden portable Unix Recovery Lease Marker reads

- [x] Record the user-reported toolchain: `go1.26.5 windows/amd64`. This confirms Go 1.26 is available on the user's Windows host; it does not establish that the full suite passed or that Unix cross-builds ran.
- [x] Inspect `host_argument_transaction_recovery_lease_marker_read_other.go`: its `Lstat` then `OpenFile` sequence lacked `O_NOFOLLOW` on Unix. A raced symlink could be followed; a raced FIFO was not covered by a portable Unix-specific regression.
- [x] Narrow the generic marker-reader build constraint so AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris select a dedicated Unix implementation while Windows retains the generic implementation.
- [x] Add `host_argument_transaction_recovery_lease_marker_read_unix.go`: preserve the invocation-scoped post-Lstat test hook and identity/size checks, but open with `unix.Open(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; inspect the opened descriptor and reject non-regular files before accepting up to 64 KiB.
- [x] Add `host_argument_transaction_recovery_lease_marker_read_unix_test.go` for exact/over-limit reads, symlink rejection, and FIFO nonblocking behavior.
- [ ] Run the Windows full suite under the user's Go 1.26.5 environment, then run Unix tests and the seven-target Unix cross-build matrix. No test command has been executed by the assistant in this iteration.
- Verification boundary: implementation and tests are committed; source inspection does not establish compilation or runtime success. CI/Actions were not inspected.

## 2026-12-28 — Fix duplicate portable receipt symlink test declaration

- [x] Record the user-reported `go test ./... -json -timeout=300s` compile failure: `TestPortableReceiptJournalReaderRejectsSymlink` was declared both in `host_argument_test.go` and `host_argument_transaction_mutation_receipt_read_other_test.go`; package compilation stopped before running tests (zero failing test cases).
- [x] Keep the existing cross-platform symlink regression in `host_argument_test.go` (it skips Linux, where the portable pathname reader is not used).
- [x] Remove only the duplicate declaration from `host_argument_transaction_mutation_receipt_read_other_test.go`; retain its regular-file and directory rejection coverage.
- [ ] Re-run `go test ./... -json -timeout=300s` under the project's Go 1.26 toolchain and inspect the full JSON output for subsequent compile/runtime failures. The fix is committed remotely, but no local Bash execution is available in this assistant container.
- Verification boundary: this resolves the specific duplicate symbol visible in the supplied compiler diagnostic by source inspection; it is not a test pass. CI/Actions were not inspected.

## 2026-12-28 — Harden portable Unix Recovery Epoch reads

- [x] Re-read the current portable epoch fallback and confirm it still performs pathname-based checks before a potentially blocking open; the fallback read cap is applied only after open succeeds.
- [x] Add `host_argument_transaction_mutation_batch_recovery_epoch_read_unix.go`: open the verified store directory, compare its descriptor identity with the expected root, then use `unix.Openat(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; reject non-regular descriptors before reading at most nine bytes.
- [x] Narrow `host_argument_transaction_mutation_batch_recovery_epoch_read_fallback.go` so the Unix implementation owns AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris targets while Linux and Windows keep their existing specialized implementations.
- [x] Add `host_argument_transaction_mutation_batch_recovery_epoch_read_unix_test.go` covering regular-file reads and the nine-byte bound, symlink rejection, and nonblocking FIFO rejection. The test uses the existing x/sys Unix dependency; no unrelated production abstraction was introduced.
- [ ] Run the new Unix epoch tests, receipt reader tests, epoch high-water/corruption tests, and Go 1.26 cross-builds on all affected targets. No Bash test command ran because this execution container has no checkout and only Go 1.23.2.
- Verification boundary: source edits were committed to `main`; implementation and tests have not been compiled or executed here. Do not report tests as passing. CI/Actions were not inspected.


## 2026-12-28 — Implement nonblocking Unix receipt journal open

- [x] Reconfirm `main` as the only branch used for this iteration. Existing non-main branches were left untouched.
- [x] Replace the Unix receipt-reader path's `Lstat` + blocking `os.Open` sequence with `unix.Open(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; inspect the opened descriptor and reject non-regular files before reading the bounded journal frame.
- [x] Scope the generic pathname reader to targets outside the Unix build-tag set, so Unix targets select the nonblocking implementation while Linux retains its existing specialized implementation.
- [x] Reuse the existing `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking` in `host_argument_transaction_mutation_receipt_read_other_unix_test.go`; no new test file was created.
- [ ] Run the FIFO regression, receipt frame/corruption tests, and cross-builds for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris using Go 1.26. The existing regression is present but has not been executed in this environment.
- [ ] Review whether the same portable fallback risk in Recovery Epoch warrants a corresponding capability split after receipt-reader validation.
- Verification boundary: source changes are committed; no Bash test, vet, or cross-build ran. Do not report the regression as passing. CI/Actions were not inspected.


## 2026-12-28 — Recheck remote main and strengthen stale-lease handoff evidence

- [x] Reconfirm the remote default branch is `main`; branch listing also shows an existing `test/gosub-three-level-loop-boundaries` branch. Leave it untouched; all ongoing work remains restricted to `main`. Latest reviewed code/test change remains `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`.
- [x] Inspect commit `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`: it strengthens `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` to require the precise `ErrHostArgumentTransactionMutationReceiptStaleEpoch` from the predecessor's `Release()`, and compares successor marker bytes before/after the stale release before validating the successor lease. This is test-only; no production behavior changed in that commit.
- [x] Re-read the updated integration test in `host_argument_test.go` and confirm its assertions cover durable receipt state/epoch, stale predecessor Save rejection, exact stale Release classification, byte-for-byte successor marker preservation, and successor lease validity.
- [ ] Execute `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` and adjacent lease lifecycle tests on Go 1.26 in the supported Bash environment. Source inspection is not a test pass.
- [ ] Keep the Go 1.26 environment gate open: this execution environment has Go 1.23.2, no repository checkout, and DNS resolution for `github.com` fails. A direct Bash `git ls-remote` attempt exited 128 with `Could not resolve host: github.com`; do not claim local Git status, tests, or commits.
- [ ] Resume with the active validation sequence above once a Go 1.26 checkout is available. Do not make production changes without a reproducible defect and runtime evidence.
- Verification boundary: no project test or vet command ran in this iteration. CI/Actions were not inspected.

---

## 2026-12-28 — Audit file-backed recovery lease release fencing

- [x] Recheck repository metadata: default branch is `main`; the remote branch listing contains `main` and an existing `test/gosub-three-level-loop-boundaries`. Do not create, switch to, modify, or delete the latter; this workflow remains on `main`.
- [x] Review `host_argument_transaction_mutation_batch_recovery_lease.go` acquisition and release paths. Acquisition checks for an existing marker before allocating a fencing epoch, allocates the epoch before marker publication, publishes with no-replace semantics, and syncs the directory before returning the lease.
- [x] Review `fileHostArgumentTransactionMutationBatchRecoveryLease.Release`: it serializes through the operation gate; distinguishes an unexpected missing marker from a same-call unlink awaiting directory-sync retry; validates a changed marker as a newer owner only when identity fields match and the successor epoch is greater; refuses to remove a changed marker; and marks the lease released only after directory sync succeeds.
- [x] Cross-check the existing takeover regression in `host_argument_test.go`: stale predecessor Release must return the stale-epoch sentinel, leave successor marker bytes unchanged, and leave the successor lease valid.
- [ ] Execute the takeover regression plus missing-marker, directory-sync retry, stale-cleanup audit, and concurrent Release lifecycle tests with Go 1.26. Static source review is not runtime verification.
- [ ] Environment gate remains open: this Bash environment has Go 1.23.2, no local checkout, and failed GitHub DNS resolution. No project test, vet, or build ran in this iteration.
- Review outcome: no reproducible production defect established; do not change lease implementation without runtime evidence. CI/Actions remain excluded.

---

## 2026-12-28 — Review fencing-epoch readers and platform implementations

- [x] Inspect the Linux epoch reader and writer in `host_argument_transaction_mutation_batch_recovery_epoch_read_linux.go` and `host_argument_transaction_mutation_batch_recovery_epoch_write_linux.go`. Directory-relative `openat` uses `O_NOFOLLOW|O_NONBLOCK`, verifies regular-file type before reading, and caps the counter read at nine bytes; publication stages and syncs the eight-byte counter before rename and directory sync.
- [x] Inspect Windows epoch reader: it opens relative to the verified store directory, rejects directory/reparse attributes and non-regular handles, and limits reads to nine bytes.
- [x] Identify an additional portable-fallback hardening target in `host_argument_transaction_mutation_batch_recovery_epoch_read_fallback.go` / `host_argument_transaction_mutation_batch_recovery_epoch_write_fallback.go`: the reader performs `Lstat` followed by blocking pathname `Open`, then `SameFile`; a hostile replacement with a FIFO between those calls can block before descriptor validation. The fallback does cap bytes after opening, but that does not prevent the open-time race.
- [ ] Add a deterministic, bounded regression for epoch-reader path replacement where supported, and evaluate a platform-safe nonblocking/no-follow fallback or explicitly document the residual race on platforms without such primitives. Do not claim the Lstat/Open check removes the race.
- [ ] Run epoch corruption, symlink, FIFO, and high-water persistence tests on native Go 1.26 targets, including the portable fallback target.
- Review outcome: Linux and Windows reader paths appear bounded and reject special files based on source inspection; portable fallback retains a check-to-open race. No production edit made because target-platform reproduction and validation are unavailable in this environment. CI/Actions remain excluded.

---

## 2026-12-28 — Tighten portable epoch-reader regression scope

- [x] Inspect the existing `TestRecoveryEpochReadUsesOpenedRootAndRejectsSymlink` and `TestRecoveryEpochReadRejectsReplacementRootIdentity` coverage in `host_argument_test.go`: they verify regular-file reads, symlink rejection, and replacement-root identity, but do not exercise FIFO/special-file substitution or the Lstat-to-open race.
- [x] Confirm the generic `readRecoveryEpochFile` implementation uses `os.Lstat`, then blocking `os.Open`, then descriptor `Stat`/`SameFile`, and only afterward performs a 9-byte bounded read. Therefore the size bound does not mitigate a FIFO blocking during `Open`.
- [x] Distinguish the platform paths: Linux and Windows route through their own descriptor-relative implementations; the `!linux && !windows` path delegates to the generic pathname reader. The concern is specifically the portable fallback and any other caller of the generic helper, not the Linux/Windows specialized reader.
- [ ] Add a fallback-target FIFO test that runs the reader in a subprocess with a hard timeout (avoid leaking a permanently blocked goroutine); include replacement-race coverage if a deterministic injection seam can be introduced without weakening production behavior.
- [ ] Decide per supported fallback OS whether a native nonblocking/no-follow implementation can be provided; otherwise document the residual race as a platform limitation rather than asserting that `Lstat`/`SameFile` closes it.
- Validation status: source inspection only; no Go 1.26 runtime tests or cross-builds executed in this environment. CI/Actions remain excluded.

---

## 2026-12-28 — Review portable WAL snapshot-open race coverage

- [x] Inspect the portable WAL fallback in `host_argument_transaction_registry_wal_fs_other.go`: `openHostArgumentTransactionWALSnapshotWithHook` performs `Lstat`, then blocking `os.Open`, then descriptor/path identity checks. As with the epoch fallback, the later `SameFile` checks cannot prevent a FIFO substituted between the first two operations from blocking in `Open`.
- [x] Inspect `host_argument_transaction_registry_wal_other_test.go`: deterministic regular-file replacement tests exist for WAL and snapshot opens, but no FIFO replacement test currently exercises the snapshot-open boundary.
- [x] Inspect `host_argument_transaction_registry_wal_unix_fallback_test.go`: it already covers FIFO replacement during snapshot-temp cleanup using `O_NONBLOCK`; that is a separate path and does not cover portable snapshot opening.
- [ ] Add a subprocess-bounded FIFO replacement regression for `openHostArgumentTransactionWALSnapshotWithHook` on a target using `host_argument_transaction_registry_wal_fs_other.go`; preserve the existing deterministic regular-file replacement test.
- [ ] Evaluate whether each remaining fallback target can use a platform-specific nonblocking/no-follow open primitive. Do not change the shared fallback to a platform-specific syscall without build-tag isolation and native target validation.
- Validation status: source/test inspection only; no Go 1.26 test or cross-build executed. CI/Actions remain excluded.

---

## 2026-12-28 — Refine fallback FIFO scope and existing test patterns

- [x] Recheck build constraints before generalizing the WAL snapshot finding: `host_argument_transaction_registry_wal_fs_other.go` is selected only when the target is not Linux, Windows, Darwin, FreeBSD, OpenBSD, NetBSD, DragonFly, AIX, or Solaris. Darwin/BSD/AIX/Solaris have dedicated descriptor-relative snapshot readers; the pathname fallback finding must not be attributed to those targets.
- [x] Confirm the recovery epoch reader fallback is broader (`!linux && !windows`) and therefore remains a separate, wider portability concern than the WAL snapshot fallback.
- [x] Inspect the existing Unix receipt-journal FIFO regression in `host_argument_transaction_mutation_receipt_read_other_unix_test.go`: it uses a bounded wait and opens a FIFO writer after timeout to release a potentially blocked reader before failing. This is a useful cleanup pattern, but it is not a subprocess hard-timeout test and does not exercise WAL/epoch snapshot paths.
- [x] Resolve the WAL `fs_other` target set using `go tool dist list` plus Go build-tag aliases: after Android→Linux, iOS→Darwin, and illumos→Solaris matching, the remaining targets are `js`, `plan9`, and `wasip1`. These do not provide a POSIX named-pipe test target; do not add an inapplicable FIFO regression to this fallback. Preserve deterministic regular-file replacement coverage instead.
- [ ] For the broader epoch fallback, split Unix-like targets from non-Unix targets if introducing `O_NONBLOCK|O_NOFOLLOW` via `x/sys/unix`; preserve a portable implementation for targets without those flags and state its limits.
- Validation status: build-tag and source inspection only; no Go 1.26 native test or cross-build executed. CI/Actions remain excluded.

---

## 2026-12-28 — Correct WAL fallback FIFO target assumptions

- [x] Use Bash `go tool dist list` and `go help buildconstraint` to resolve implicit GOOS aliases: Android also matches Linux, iOS also matches Darwin, and illumos also matches Solaris.
- [x] Derive the actual `host_argument_transaction_registry_wal_fs_other.go` target set from its build constraint: among the listed GOOS values, only `js`, `plan9`, and `wasip1` remain. The earlier suggestion to target illumos for this fallback was incorrect because illumos selects the Solaris implementation.
- [x] Correct the active queue: do not add a POSIX FIFO regression to the WAL `fs_other` target set. Keep its deterministic regular-file replacement coverage; prioritize FIFO tests for the broader epoch fallback only on Unix-like targets that can create named pipes.
- [ ] Split the epoch fallback by supported OS capability and add a FIFO-safe reader implementation for applicable Unix targets; retain an explicit conservative fallback for targets without the required open flags/APIs.
- Validation boundary: only Go toolchain metadata/build-tag resolution was run under local Go 1.23.2. No repository checkout, project test, cross-build, or production edit. Go 1.26 environment gate remains open; CI/Actions excluded.

---

## 2026-12-28 — Identify an existing Unix FIFO regression failure in receipt reading

- [x] Re-read `host_argument_transaction_mutation_receipt_read_other.go`: its `!linux` implementation performs `Lstat` followed by blocking `os.Open`, then validates descriptor identity. A FIFO substituted before/during the open can block before the later checks.
- [x] Re-read `host_argument_transaction_mutation_receipt_read_other_unix_test.go`: `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking` runs that reader against a FIFO and waits two seconds. On timeout it opens a writer to release the blocked reader, then calls `t.Fatal`. Thus the test is a failure detector, not evidence that the current reader passes; source inspection predicts a failure on FIFO-capable targets selecting the `!linux` reader.
- [x] Confirm the existing Unix test's target set (`aix || darwin || dragonfly || freebsd || netbsd || openbsd || solaris`) and that the repository already depends on `golang.org/x/sys/unix`. Existing Darwin/BSD/AIX/Solaris WAL implementations demonstrate descriptor-relative `openat` and nonblocking/no-follow flags on several of those targets, but do not by themselves prove every Unix target's exact API availability.
- [x] Reconfirm the Recovery Epoch fallback has the same Lstat-to-blocking-Open weakness, with broader `!linux && !windows` selection; its generic helper additionally caps the read at nine bytes only after open succeeds.
- [ ] Fix the Unix receipt reader with a platform-scoped nonblocking/no-follow open, validate regular-file type before reading, and retain the existing frame-size validation. Keep a separate conservative reader for targets without those primitives.
- [ ] Apply the same capability split to Recovery Epoch reader; use directory-relative open where supported and preserve the nine-byte bound.
- [ ] Run `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking`, receipt corruption/frame-boundary tests, and epoch symlink/FIFO/high-water tests natively on Go 1.26 for each affected target. Do not mark these tests passing from static inspection.
- Finding classification: deterministic source-level defect in the current Unix receipt reader/test contract; runtime test has not been executed in this environment. No production code changed in this review because no Go 1.26 checkout/native Unix runner is available. CI/Actions excluded.

---

## Latest source-review notes (2026-12-28)


### 2026-12-28 — Recheck Windows root-relative recovery-gate open and timeout coverage

- [x] Re-read `openWindowsRecoveryGateAtRoot`: it pins the verified root directory handle, uses relative `NtCreateFile` with `FILE_OPEN_REPARSE_POINT` and no delete sharing, then verifies the returned handle is a regular non-reparse disk file. Existing-entry handling is an exclusive `FILE_CREATE` followed by `FILE_OPEN` on the name-collision path; it does not block on the package-local semaphore while the OS lock is held.
- [x] Re-read `acquireHostArgumentTransactionMutationBatchRecoveryGateWithOpener`: local semaphore wait is context-selectable; the native open itself is synchronous and has no cancellation primitive in this wrapper; after open, cancellation is checked before attempting the nonblocking OS lock and again after lock/identity validation.
- [x] Confirm existing coverage includes root replacement rejection, regular gate creation, root-relative competing-process serialization, and injected opener/validation cancellation cleanup. The injected opener test does not establish cancellation of a blocked native `NtCreateFile` call.
- [x] Review conclusion: no deterministic source-level deadlock was established. The reported stack's `0s` elapsed time remains consistent with the suite-wide timeout firing as this test began. Do not add an async goroutine wrapper around the native open: without a cancellable kernel operation that could leak a blocked goroutine and file/root handles.
- [ ] Obtain isolated Go 1.26.5 Windows results for `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` and `TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary`; if the former still hangs, capture its own timeout stack and elapsed time before changing native gate behavior.
- Validation: GitHub source review only. No local checkout, Windows runtime, Go 1.26.5 execution, or cross-build was available in this session. CI/Actions remain excluded.


### 2026-12-28 — Verify ambiguous recovery-lease publication failure contract

- [x] Re-read `TestRecoveryLeaseAcquireUsesInjectedDirectorySyncBoundary` and the `Acquire` publication sequence. The existing contract intentionally returns no lease when the post-publication directory sync fails, while retaining the visible marker: the sync result is ambiguous, so the store must fail closed rather than silently roll back ownership state.
- [x] Confirm the regression test requires explicit, externally verified stale-owner cleanup before that marker can be reclaimed. This is deliberate crash-safety behavior, not an orphan that may be automatically deleted or a safe case for Acquire to return a lease alongside an error.
- [x] Confirm the epoch sync-failure regression separately consumes the uncertain epoch and ensures the next acquisition advances to the next value instead of reusing it.
- [ ] Keep native Go 1.26.5 execution of the lease publication, epoch high-water, and Windows takeover regressions as an open validation gate; source inspection does not establish runtime success.
- Validation: existing test and production source reviewed on GitHub; no code changed and no test executed in this session. CI/Actions remain excluded.


### 2026-12-28 — Bind lease release authorization to an intact stale-cleanup audit

- [x] Re-read the release path: when the active marker is absent, a lease object may complete release only after finding a verified stale-cleanup audit bound to the exact original marker digest and operation identity.
- [x] Add `TestRecoveryLeaseReleaseRejectsTamperedStaleCleanupAudit`: acquire a lease, perform explicitly verified stale cleanup, alter the persisted audit's marker digest, and assert that the old lease's `Release` fails with the stale-epoch error instead of accepting the altered evidence.
- [ ] Run this regression together with `TestVerifiedStaleLeaseCleanupWaitsForInFlightReceiptPublication`, `TestMutationBatchRecoveryLeaseReleaseRejectsUnexpectedMissingMarker`, and the two Windows takeover/fencing regressions on Go 1.26.5.
- Validation: test added by source update only; it has not been executed in this environment. No claim of test success. CI/Actions remain excluded.


### 2026-12-28 — Reject ambiguous stale-cleanup audit JSON

- [x] Re-read the cleanup-audit reader and compare its decoder with the lease-marker decoder. The marker decoder rejects duplicate keys, unknown fields, and trailing JSON, but cleanup audits used permissive `json.Unmarshal`, which silently accepts duplicate keys and unknown fields.
- [x] Add a dedicated strict cleanup-audit decoder. It rejects duplicate keys (including case-insensitive aliases accepted by encoding/json), non-object roots, trailing JSON, and unknown fields before returning audit evidence.
- [x] Route stale-cleanup audit verification through the strict decoder; malformed evidence now fails closed rather than being interpreted using encoding/json's last-key-wins behavior.
- [x] Add focused regressions for valid audit JSON, duplicate keys, case-insensitive duplicate aliases, unknown fields, and trailing JSON in the existing consolidated `host_argument_test.go`.
- [ ] Execute the focused decoder and stale-cleanup release regressions under Go 1.26.5, followed by the relevant lease tests and full package suite. This environment has no repository checkout and cannot run the required native Windows validation.
- Validation: source and test changes committed directly to `main`; no local Bash test was run. CI/Actions remain excluded.


### 2026-12-28 — Record Windows Recovery Lease Release timeout after publisher-error regression

- [x] Record the user-reported `go test ./... -json -timeout=300s` result: exit 1 after the five-minute package timeout, with `TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError` as the only reported active test.
- [x] Trace the supplied stack to `lease.Release()` -> `removeRecoveryEntryAtRoot` -> deferred `dir.Close()` -> Windows `CloseHandle` at `host_argument_transaction_recovery_lease_marker_root_windows.go:77`. The publisher callback and its injected error assertions occur before the deferred Release, so the evidence localizes the stall to cleanup after publication-error propagation, not to the publisher callback.
- [x] Inspect the Windows removal implementation: it opens a read-only child handle, verifies exact bytes and identity, reopens the same entry with DELETE access, marks that handle for deletion, closes the child handle, then returns through the directory-handle close defer. The stack alone does not establish whether the kernel close is blocked by pending deletion, a filesystem/filter driver, or another Windows handle interaction.
- [ ] Re-run `go test . -run '^TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError$' -count=1 -v -timeout=45s` on Go 1.26.5 Windows with an outer command timeout above 60 seconds, preserving the complete stack if it reproduces.
- [ ] Run the successful Windows root-relative marker removal regression `TestRecoveryLeaseMarkerRootReadAndRemove` independently. Do not use `TestRecoveryLeaseMarkerRootRemovalRejectsReplacedContents` as the unlink-path probe: it rejects changed bytes before reaching the delete operation and therefore cannot exercise the hanging successful-removal path. Then run the Release regression independently to distinguish low-level removal from lease lifecycle.
- [ ] Add narrowly scoped phase diagnostics or an injectable close boundary only after the isolated run confirms the exact blocking phase; do not weaken pinned-root deletion, skip closing handles, or change publisher error propagation as a speculative workaround.
- Validation: user-reported full-suite run failed by timeout; no local checkout or Windows runtime is available in the assistant execution container. No test pass is inferred. CI/Actions remain excluded.


### 2026-12-28 — Correct the Windows marker-removal isolation probe

- [x] Inspect the existing positive-path regression `TestRecoveryLeaseMarkerRootReadAndRemove`: it writes a marker, reads it, calls `removeRecoveryEntryAtRoot` with matching bytes, and verifies the entry is absent. This is the correct isolated probe for the successful unlink path.
- [x] Correct the prior diagnostic recommendation: `TestRecoveryLeaseMarkerRootRemovalRejectsReplacedContents` intentionally supplies mismatching expected bytes and returns before opening the DELETE handle or calling `NtSetInformationFile`; it cannot reproduce a hang at the directory-handle close after successful deletion.
- [ ] Run `go test . -run '^TestRecoveryLeaseMarkerRootReadAndRemove$' -count=1 -v -timeout=45s` on Go 1.26.5 Windows. If it times out at the same directory CloseHandle, the problem is in the low-level successful removal path and not specific to Lease.Release.
- [ ] If the positive low-level removal test passes, run `go test . -run '^TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError$' -count=1 -v -timeout=45s` and compare the Release path. Keep the outer shell/reply timeout above 60 seconds so the Go timeout stack is preserved.
- Validation: source/test inspection only; no local checkout or Windows runtime is available here. No tests executed. CI/Actions remain excluded.


### 2026-12-28 — Confirm the Go 1.26.5 Windows close boundary

- [x] Inspect the Go 1.26.5 Windows runtime source used by the reported toolchain. `internal/poll.(*FD).Close` decrements the descriptor reference and waits for destruction; `FD.destroy` unregisters the poller and calls `syscall.CloseHandle` for ordinary file handles. This is consistent with the supplied stack and confirms the observed block is inside the native handle-close call, not in the lease mutex, marker read, or Go file I/O path.
- [x] Re-check `removeRecoveryEntryAtRoot`: the read handle is explicitly closed before the delete-capable handle is opened; the delete-capable child handle is explicitly closed after the synchronous `NtSetInformationFile(FileDispositionInformation)` call; only then does the deferred parent directory handle close run. The source uses a synchronous child handle and validates the NTSTATUS/IO_STATUS_BLOCK, but source inspection cannot establish why the filesystem blocks while closing the parent handle.
- [ ] Use the positive-path test `TestRecoveryLeaseMarkerRootReadAndRemove` as the first Windows isolation run, then compare with `TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError`. If the positive-path test reproduces, add phase-level test instrumentation around directory open, child open/read/close, disposition call, delete-handle close, and parent close before changing production behavior.
- Validation: Go 1.26.5 runtime source and repository source inspected remotely; no project tests executed because this environment has no checkout or Windows runtime. No production change is justified yet. CI/Actions remain excluded.


### 2026-12-28 — Review Go os.File wrapping of native Windows directory handles

- [x] Trace the directory-handle construction in `openHostArgumentTransactionStoreDirectoryPlatform`: `CreateFile` returns a synchronous directory handle, `os.NewFile` wraps it, metadata and reparse-point checks run, and callers later pass `dir.Fd()` as `OBJECT_ATTRIBUTES.RootDirectory` to synchronous `NtCreateFile` calls.
- [x] Compare with Go 1.26.5 Windows `os.File.Fd` and `internal/poll.FD.Close/destroy`: `Fd` disassociates the handle from IOCP before exposing it; Close waits for FD destruction, which ultimately invokes `CloseHandle`. No project-owned asynchronous operation or outstanding read on the parent directory handle is apparent in the inspected removal path.
- [x] This reduces (but does not eliminate) the likelihood that an outstanding Go file-I/O operation is keeping the parent directory descriptor alive. It does not explain a native `CloseHandle` stall, and it is not sufficient evidence to change the handle wrapper or bypass `os.File.Close`.
- [ ] On the affected Windows host, run `TestRecoveryLeaseMarkerRootReadAndRemove` first. If it reproduces, instrument only the test path with phase logs immediately before/after directory open, child read close, DELETE-handle open, `NtSetInformationFile`, DELETE-handle close, and parent close. Capture whether the native call returns and whether the child entry is absent before the parent close.
- Validation: remote source review only; no Go tests executed. No production changes. CI/Actions excluded.


### 2026-12-28 — Corrected Windows os.File runtime interpretation

- [x] Inspect Go 1.26.5 `internal/syscall/windows.IsNonblock`: it queries `FileModeInformation` with `NtQueryInformationFile` and classifies handles carrying synchronous-I/O mode bits as blocking.
- [x] The project's directory `CreateFile` flags do not include `FILE_FLAG_OVERLAPPED`, and the native child opens explicitly request `FILE_SYNCHRONOUS_IO_NONALERT`. Therefore `os.NewFile` wraps these as blocking handles; subsequent `dir.Fd()` does not disassociate an IOCP association because the descriptor is not pollable/overlapped. Correct the earlier shorthand that implied this path necessarily disassociates IOCP.
- [x] Go's `os.NewFile` does perform the `IsNonblock` query during wrapping, but that occurs immediately after handle creation, before this path issues child operations. The supplied hang stack is later in `CloseHandle`; there is no evidence that the initial mode query is the reported blocking point.
- [ ] Keep the next experiment unchanged: run the positive-path `TestRecoveryLeaseMarkerRootReadAndRemove` on the affected Windows host; if it reproduces, collect phase logs around the native operations before making a production change.
- Validation: Go 1.26.5 source inspection and repository source inspection only; no project tests executed. No production changes. CI/Actions excluded.


### 2026-12-28 — Cross-path check of Windows pinned-directory close

- [x] Confirm the pinned root is opened by `CreateFile` with read-attributes, synchronize, list-directory, and add-file access, shared read/write/delete, and backup-semantics plus open-reparse-point flags. It is then checked for directory type, captured identity, and non-reparse status.
- [x] Compare the marker removal path with independent Windows code paths: `cleanupRecoveryTempsAtRootWithEnumerationHook`, `cleanupHostArgumentTransactionStoreOrphanTemps`, marker reads, marker publication, and directory sync all open the same pinned-root abstraction and close the resulting `os.File` handle. The temp cleanup and staging cleanup paths also perform child unlink operations before closing the root handle.
- [x] This indicates the observed parent-directory `CloseHandle` stall may be a shared pinned-directory-handle lifecycle issue rather than unique to marker removal. It is not proof: these paths may differ in filesystem state, access pattern, or whether the directory contains pending-delete entries.
- [x] The shared close path means a useful discriminating experiment should compare: (1) open/validate/close an otherwise idle pinned directory; (2) open/read/close a child then close the directory; (3) open DELETE child, mark delete, close child, then close directory. Keep each case in an isolated temporary directory and log before/after each close. This can be implemented as Windows-only tests using the existing helpers, without weakening production behavior.
- [ ] Do not change production handle flags or replace `os.File.Close` until the above cases run on the affected Windows filesystem. In particular, do not remove the parent close or ignore close errors.
- Validation: source inspection only; no Go tests executed. CI/Actions excluded.


### 2026-12-28 — Add isolated Windows pinned-directory close probes

- [x] Added Windows-only `TestWindowsPinnedDirectoryCloseStages` in the existing Windows platform test file, with three independent subtests: idle directory open/close; child open/read/close followed by parent close; and DELETE child open/disposition/close followed by parent close.
- [x] Each operation emits a `t.Log` stage marker. Run with `-v` and a bounded Go timeout to identify the last completed native-handle boundary if the affected host stalls.
- [x] The delete case verifies the child pathname is absent after the DELETE handle closes and before the parent directory close, separating namespace completion from the final parent-handle close.
- [ ] Execute on the affected Windows host before changing production handle behavior. Suggested command: `go test . -run '^TestWindowsPinnedDirectoryCloseStages$' -count=1 -v -timeout=60s`; keep the outer command timeout above 75 seconds so the Go timeout stack is retained.
- Validation: source edit only; no Windows runtime available in this environment. No Go tests claimed. CI/Actions excluded.


### 2026-12-28 — Avoid redundant Windows receipt-directory handle close after no-op sync

- [x] Triage the new Windows timeout in `TestMutationBatchReconcilesInOrderAndPersistsEachReceipt`: the stack reaches `FileHostArgumentTransactionMutationReceiptStore.Save -> syncRoot -> syncHostArgumentTransactionStoreDirectory -> dir.Close -> CloseHandle`.
- [x] Confirm Windows reports receipt directory-entry sync as unsupported and `syncWALSnapshotDirectory` is a no-op on `!unix`. The previous receipt `syncRoot` path nevertheless opened a verified directory handle solely to run that no-op and immediately close the handle.
- [x] Change the default receipt `syncRoot` path to skip this redundant open/close when `DirectorySyncSupported()` is false. The Save call sites reach this boundary only after journal reading/validation or publication through the verified pinned-directory path. Explicit injected `syncDirectory` callbacks retain their existing root-validation and error-propagation behavior; platforms with real directory sync retain the platform implementation.
- [x] Existing tests already cover observable injected sync failures, retry after ambiguous publication, directory-sync capability reporting, removed roots, and replacement directories. These paths were reviewed as regression coverage; they were not executed in this environment.
- [ ] Run the focused Windows regression first: `go test . -run '^(TestMutationBatchReconcilesInOrderAndPersistsEachReceipt|TestFileMutationReceiptStoreDirectorySyncCapabilityMatchesPlatformImplementation|TestFileMutationReceiptStoreReportsRemovedDirectory|TestFileMutationReceiptStoreRejectsBackingPathReplacedByFile|TestFileMutationReceiptStoreRejectsBackingDirectoryReplacedByDirectory)$' -count=1 -v -timeout=90s`. Then run the previously added `TestWindowsPinnedDirectoryCloseStages` separately to continue diagnosing the broader CloseHandle issue.
- Validation: remote source change and test-coverage review only. No Go tests executed; Windows runtime is unavailable in this environment. CI/Actions excluded.


### 2026-12-28 — Isolate Windows recovery-epoch child-handle close

- [x] Triage `TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion`: the new stack no longer points at receipt-directory sync. It stops in `readRecoveryEpochFileAtRecoveryRoot` at the deferred `file.Close()`, after the epoch file has been opened relative to the pinned recovery root, metadata-validated, and read.
- [x] Confirm the Windows epoch reader closes the child epoch file before the deferred parent directory handle. The reported stack identifies the child file's `CloseHandle`, not the receipt store's directory-sync path. The earlier receipt sync optimization therefore does not address this independent close boundary.
- [x] Extend `TestWindowsPinnedDirectoryCloseStages` with `read-recovery-epoch-through-pinned-root`, which writes a valid eight-byte epoch counter and invokes the exact production Windows reader. This complements the generic child-read/parent-close probe and isolates the epoch reader's complete open/validate/read/child-close/parent-close sequence.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root$' -count=1 -v -timeout=60s` on the affected Windows host. Compare with the existing `read-child-then-close-directory` subtest and capture the final stage.
- [ ] If the epoch-reader probe hangs, collect a second stack and filesystem/antivirus context before changing handle access flags or replacing `os.File.Close`. Do not skip closing the epoch handle: that would leak handles and weaken lifecycle guarantees.
- Validation: remote source inspection and Windows-only test addition; no Go tests executed here. CI/Actions excluded.
 -count=1 -v -timeout=60s` passed (exit 0). This confirms the corrected stale-owner atomic-host-boundary regression passes independently; it does not validate the full package or the other test that appeared in the earlier timeout stack.
- [ ] Run `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` independently under Go 1.26.5 Windows, then run it together with `TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary`. The second reported test previously appeared in the timeout stack with `(0s)` elapsed and was inside the Windows gate-open syscall when the package-wide 5-minute alarm fired. The report does not establish an isolated hang; use a dedicated timeout before diagnosing a gate deadlock.
- [ ] Re-run the full package suite with a test timeout comfortably above 5 minutes and an outer command timeout that also exceeds it. The user's command wrapper currently reports its own timeout at 5m15s, so a longer Go `-timeout` alone will not help unless the outer execution limit is raised too.
- [x] Review the Windows recovery-gate open path and the existing cancellation regressions. The production opener performs synchronous `NtCreateFile` before the caller's post-open context check; the cancellation-during-open test exercises a deliberately blocked injected opener, not a blocked native filesystem syscall. The reported stack identifies the syscall active at the package alarm, but because the test had just started (`0s`) it does not prove the native open itself hung. Do not alter gate semantics until the second test is run alone with a dedicated timeout and its own elapsed-time/stack evidence.
- Validation: test assertion change committed as `6670fe9`; no test execution occurred in the assistant environment.

## 2026-12-28 — Make Recovery Lease Marker publication platform-API aware

- [x] Audit the complete marker lifecycle after the read/remove hardening. Publication still used `publishRecoveryLeaseMarkerAtRootWithOps` with joined pathnames on every non-Linux/non-Windows Unix target, so the root could be replaced between validation and link creation.
- [x] Add a descriptor-relative Unix publisher for Darwin, DragonFly, FreeBSD, NetBSD, and OpenBSD. It opens and verifies the root directory, creates the private temp entry with `openat(O_CREAT|O_EXCL|O_NOFOLLOW)`, writes and syncs the inode, publishes with no-replace `Linkat`, unlinks the private name relative to the same directory descriptor, and syncs the directory when the platform reports support.
- [x] Narrow the `Linkat` implementation build constraint to the five targets that actually expose `unix.Linkat` in `golang.org/x/sys v0.28.0`.
- [x] Add an AIX/Solaris-specific publisher that retains the existing no-replace path-based fallback. Source inspection found `Openat` and `Unlinkat` declarations but no `Linkat` wrapper for AIX or Solaris in this dependency version; do not make unsupported API calls or claim equivalent root-path race protection on these two targets.
- [x] Add regression tests for successful publication, temp-name cleanup, existing final-name no-replace behavior, and rejection of a replaced root identity.
- [ ] Execute the marker publish/read/remove regressions, full Windows suite, and the seven-target Unix cross-build matrix under Go 1.26.5. The user's last reported command only confirmed `go version`; no project test result has been supplied for these commits.
- Security boundary: descriptor-relative publication is implemented only where `Linkat` is available. AIX/Solaris retain a documented pathname fallback. Descriptor-relative removal still has a final same-name replacement window before `unlinkat`. CI/Actions were not inspected.

## 2026-12-28 — Pin the Unix Recovery Lease Marker root during removals

- [x] Audit the removal path separately from the root-relative reader. The existing `removeRecoveryEntryAtRoot` lived in the generic `!linux && !windows` fallback and used joined pathnames plus `os.Remove`, so Unix root-path replacement could redirect the final unlink despite the newly pinned read path.
- [x] Narrow `host_argument_transaction_recovery_lease_marker_root_fallback.go` to non-Linux/non-Windows/non-listed-Unix targets.
- [x] Add `host_argument_transaction_recovery_lease_marker_remove_unix.go`. It opens and identity-checks the root directory, uses `openat` with `O_NOFOLLOW|O_NONBLOCK` to inspect the entry, verifies inode identity and exact bounded contents, revalidates the root pathname, reopens the entry relative to the pinned directory, and unlinks through `unlinkat`.
- [x] Add deterministic tests for a root replacement after the initial metadata check and a same-content entry replacement. The root replacement must not redirect deletion into the replacement directory; the same-content replacement must not be mistaken for the originally inspected inode.
- [x] Inspect `golang.org/x/sys v0.28.0` Unix syscall declarations: `Openat` and `Unlinkat` are declared for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris. This is source/API inspection only, not cross-compilation.
- [ ] Run the new removal regressions and the complete Unix reader/epoch/receipt test matrix with Go 1.26.5; run the full Windows suite and Unix cross-builds. No tests were executed by the assistant in this iteration.
- Security boundary: descriptor-relative `unlinkat` prevents root pathname replacement from redirecting the operation. A final same-name replacement can still race between the last identity check and `unlinkat`; this fallback therefore retains the trusted, owner-controlled recovery-directory assumption and does not claim an atomic inode-bound unlink. CI/Actions were not inspected.

## 2026-12-28 — Pin the Unix Recovery Lease Marker root during reads

- [x] Inspect the portable `readRecoveryLeaseMarkerAtRoot` path: it validated the root pathname and then reopened the marker by a joined pathname, leaving a root-directory replacement window between validation and entry open.
- [x] Remove the generic pathname-based root-read implementation from `host_argument_transaction_recovery_lease_marker_root_fallback.go` while retaining its portable removal fallback.
- [x] Add `host_argument_transaction_recovery_lease_marker_root_unix.go`: open the store directory, compare the opened directory identity to the expected root, then use `unix.Openat(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; reject non-regular files and retain the 64 KiB bound.
- [x] Preserve the pathname-based root-reader fallback for JS/WASI and other non-Linux/non-Windows/non-Unix targets in `host_argument_transaction_recovery_lease_marker_root_other.go`; the Unix split must not leave those build targets without an implementation.
- [x] Extend the existing Unix marker reader test file with root-relative regular-file, symlink, and FIFO cases; keep tests consolidated within the same module test file.
- [ ] Validate direct and root-relative marker tests on Go 1.26.5 for supported Unix targets and run the full Windows suite. No tests were executed by the assistant in this iteration.
- Verification boundary: implementation and regression tests are committed; compile/runtime success remains unverified. CI/Actions were not inspected.

## 2026-12-28 — Harden portable Unix Recovery Lease Marker reads

- [x] Record the user-reported toolchain: `go1.26.5 windows/amd64`. This confirms Go 1.26 is available on the user's Windows host; it does not establish that the full suite passed or that Unix cross-builds ran.
- [x] Inspect `host_argument_transaction_recovery_lease_marker_read_other.go`: its `Lstat` then `OpenFile` sequence lacked `O_NOFOLLOW` on Unix. A raced symlink could be followed; a raced FIFO was not covered by a portable Unix-specific regression.
- [x] Narrow the generic marker-reader build constraint so AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris select a dedicated Unix implementation while Windows retains the generic implementation.
- [x] Add `host_argument_transaction_recovery_lease_marker_read_unix.go`: preserve the invocation-scoped post-Lstat test hook and identity/size checks, but open with `unix.Open(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; inspect the opened descriptor and reject non-regular files before accepting up to 64 KiB.
- [x] Add `host_argument_transaction_recovery_lease_marker_read_unix_test.go` for exact/over-limit reads, symlink rejection, and FIFO nonblocking behavior.
- [ ] Run the Windows full suite under the user's Go 1.26.5 environment, then run Unix tests and the seven-target Unix cross-build matrix. No test command has been executed by the assistant in this iteration.
- Verification boundary: implementation and tests are committed; source inspection does not establish compilation or runtime success. CI/Actions were not inspected.

## 2026-12-28 — Fix duplicate portable receipt symlink test declaration

- [x] Record the user-reported `go test ./... -json -timeout=300s` compile failure: `TestPortableReceiptJournalReaderRejectsSymlink` was declared both in `host_argument_test.go` and `host_argument_transaction_mutation_receipt_read_other_test.go`; package compilation stopped before running tests (zero failing test cases).
- [x] Keep the existing cross-platform symlink regression in `host_argument_test.go` (it skips Linux, where the portable pathname reader is not used).
- [x] Remove only the duplicate declaration from `host_argument_transaction_mutation_receipt_read_other_test.go`; retain its regular-file and directory rejection coverage.
- [ ] Re-run `go test ./... -json -timeout=300s` under the project's Go 1.26 toolchain and inspect the full JSON output for subsequent compile/runtime failures. The fix is committed remotely, but no local Bash execution is available in this assistant container.
- Verification boundary: this resolves the specific duplicate symbol visible in the supplied compiler diagnostic by source inspection; it is not a test pass. CI/Actions were not inspected.

## 2026-12-28 — Harden portable Unix Recovery Epoch reads

- [x] Re-read the current portable epoch fallback and confirm it still performs pathname-based checks before a potentially blocking open; the fallback read cap is applied only after open succeeds.
- [x] Add `host_argument_transaction_mutation_batch_recovery_epoch_read_unix.go`: open the verified store directory, compare its descriptor identity with the expected root, then use `unix.Openat(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; reject non-regular descriptors before reading at most nine bytes.
- [x] Narrow `host_argument_transaction_mutation_batch_recovery_epoch_read_fallback.go` so the Unix implementation owns AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris targets while Linux and Windows keep their existing specialized implementations.
- [x] Add `host_argument_transaction_mutation_batch_recovery_epoch_read_unix_test.go` covering regular-file reads and the nine-byte bound, symlink rejection, and nonblocking FIFO rejection. The test uses the existing x/sys Unix dependency; no unrelated production abstraction was introduced.
- [ ] Run the new Unix epoch tests, receipt reader tests, epoch high-water/corruption tests, and Go 1.26 cross-builds on all affected targets. No Bash test command ran because this execution container has no checkout and only Go 1.23.2.
- Verification boundary: source edits were committed to `main`; implementation and tests have not been compiled or executed here. Do not report tests as passing. CI/Actions were not inspected.


## 2026-12-28 — Implement nonblocking Unix receipt journal open

- [x] Reconfirm `main` as the only branch used for this iteration. Existing non-main branches were left untouched.
- [x] Replace the Unix receipt-reader path's `Lstat` + blocking `os.Open` sequence with `unix.Open(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; inspect the opened descriptor and reject non-regular files before reading the bounded journal frame.
- [x] Scope the generic pathname reader to targets outside the Unix build-tag set, so Unix targets select the nonblocking implementation while Linux retains its existing specialized implementation.
- [x] Reuse the existing `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking` in `host_argument_transaction_mutation_receipt_read_other_unix_test.go`; no new test file was created.
- [ ] Run the FIFO regression, receipt frame/corruption tests, and cross-builds for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris using Go 1.26. The existing regression is present but has not been executed in this environment.
- [ ] Review whether the same portable fallback risk in Recovery Epoch warrants a corresponding capability split after receipt-reader validation.
- Verification boundary: source changes are committed; no Bash test, vet, or cross-build ran. Do not report the regression as passing. CI/Actions were not inspected.


## 2026-12-28 — Recheck remote main and strengthen stale-lease handoff evidence

- [x] Reconfirm the remote default branch is `main`; branch listing also shows an existing `test/gosub-three-level-loop-boundaries` branch. Leave it untouched; all ongoing work remains restricted to `main`. Latest reviewed code/test change remains `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`.
- [x] Inspect commit `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`: it strengthens `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` to require the precise `ErrHostArgumentTransactionMutationReceiptStaleEpoch` from the predecessor's `Release()`, and compares successor marker bytes before/after the stale release before validating the successor lease. This is test-only; no production behavior changed in that commit.
- [x] Re-read the updated integration test in `host_argument_test.go` and confirm its assertions cover durable receipt state/epoch, stale predecessor Save rejection, exact stale Release classification, byte-for-byte successor marker preservation, and successor lease validity.
- [ ] Execute `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` and adjacent lease lifecycle tests on Go 1.26 in the supported Bash environment. Source inspection is not a test pass.
- [ ] Keep the Go 1.26 environment gate open: this execution environment has Go 1.23.2, no repository checkout, and DNS resolution for `github.com` fails. A direct Bash `git ls-remote` attempt exited 128 with `Could not resolve host: github.com`; do not claim local Git status, tests, or commits.
- [ ] Resume with the active validation sequence above once a Go 1.26 checkout is available. Do not make production changes without a reproducible defect and runtime evidence.
- Verification boundary: no project test or vet command ran in this iteration. CI/Actions were not inspected.

---

## 2026-12-28 — Audit file-backed recovery lease release fencing

- [x] Recheck repository metadata: default branch is `main`; the remote branch listing contains `main` and an existing `test/gosub-three-level-loop-boundaries`. Do not create, switch to, modify, or delete the latter; this workflow remains on `main`.
- [x] Review `host_argument_transaction_mutation_batch_recovery_lease.go` acquisition and release paths. Acquisition checks for an existing marker before allocating a fencing epoch, allocates the epoch before marker publication, publishes with no-replace semantics, and syncs the directory before returning the lease.
- [x] Review `fileHostArgumentTransactionMutationBatchRecoveryLease.Release`: it serializes through the operation gate; distinguishes an unexpected missing marker from a same-call unlink awaiting directory-sync retry; validates a changed marker as a newer owner only when identity fields match and the successor epoch is greater; refuses to remove a changed marker; and marks the lease released only after directory sync succeeds.
- [x] Cross-check the existing takeover regression in `host_argument_test.go`: stale predecessor Release must return the stale-epoch sentinel, leave successor marker bytes unchanged, and leave the successor lease valid.
- [ ] Execute the takeover regression plus missing-marker, directory-sync retry, stale-cleanup audit, and concurrent Release lifecycle tests with Go 1.26. Static source review is not runtime verification.
- [ ] Environment gate remains open: this Bash environment has Go 1.23.2, no local checkout, and failed GitHub DNS resolution. No project test, vet, or build ran in this iteration.
- Review outcome: no reproducible production defect established; do not change lease implementation without runtime evidence. CI/Actions remain excluded.

---

## 2026-12-28 — Review fencing-epoch readers and platform implementations

- [x] Inspect the Linux epoch reader and writer in `host_argument_transaction_mutation_batch_recovery_epoch_read_linux.go` and `host_argument_transaction_mutation_batch_recovery_epoch_write_linux.go`. Directory-relative `openat` uses `O_NOFOLLOW|O_NONBLOCK`, verifies regular-file type before reading, and caps the counter read at nine bytes; publication stages and syncs the eight-byte counter before rename and directory sync.
- [x] Inspect Windows epoch reader: it opens relative to the verified store directory, rejects directory/reparse attributes and non-regular handles, and limits reads to nine bytes.
- [x] Identify an additional portable-fallback hardening target in `host_argument_transaction_mutation_batch_recovery_epoch_read_fallback.go` / `host_argument_transaction_mutation_batch_recovery_epoch_write_fallback.go`: the reader performs `Lstat` followed by blocking pathname `Open`, then `SameFile`; a hostile replacement with a FIFO between those calls can block before descriptor validation. The fallback does cap bytes after opening, but that does not prevent the open-time race.
- [ ] Add a deterministic, bounded regression for epoch-reader path replacement where supported, and evaluate a platform-safe nonblocking/no-follow fallback or explicitly document the residual race on platforms without such primitives. Do not claim the Lstat/Open check removes the race.
- [ ] Run epoch corruption, symlink, FIFO, and high-water persistence tests on native Go 1.26 targets, including the portable fallback target.
- Review outcome: Linux and Windows reader paths appear bounded and reject special files based on source inspection; portable fallback retains a check-to-open race. No production edit made because target-platform reproduction and validation are unavailable in this environment. CI/Actions remain excluded.

---

## 2026-12-28 — Tighten portable epoch-reader regression scope

- [x] Inspect the existing `TestRecoveryEpochReadUsesOpenedRootAndRejectsSymlink` and `TestRecoveryEpochReadRejectsReplacementRootIdentity` coverage in `host_argument_test.go`: they verify regular-file reads, symlink rejection, and replacement-root identity, but do not exercise FIFO/special-file substitution or the Lstat-to-open race.
- [x] Confirm the generic `readRecoveryEpochFile` implementation uses `os.Lstat`, then blocking `os.Open`, then descriptor `Stat`/`SameFile`, and only afterward performs a 9-byte bounded read. Therefore the size bound does not mitigate a FIFO blocking during `Open`.
- [x] Distinguish the platform paths: Linux and Windows route through their own descriptor-relative implementations; the `!linux && !windows` path delegates to the generic pathname reader. The concern is specifically the portable fallback and any other caller of the generic helper, not the Linux/Windows specialized reader.
- [ ] Add a fallback-target FIFO test that runs the reader in a subprocess with a hard timeout (avoid leaking a permanently blocked goroutine); include replacement-race coverage if a deterministic injection seam can be introduced without weakening production behavior.
- [ ] Decide per supported fallback OS whether a native nonblocking/no-follow implementation can be provided; otherwise document the residual race as a platform limitation rather than asserting that `Lstat`/`SameFile` closes it.
- Validation status: source inspection only; no Go 1.26 runtime tests or cross-builds executed in this environment. CI/Actions remain excluded.

---

## 2026-12-28 — Review portable WAL snapshot-open race coverage

- [x] Inspect the portable WAL fallback in `host_argument_transaction_registry_wal_fs_other.go`: `openHostArgumentTransactionWALSnapshotWithHook` performs `Lstat`, then blocking `os.Open`, then descriptor/path identity checks. As with the epoch fallback, the later `SameFile` checks cannot prevent a FIFO substituted between the first two operations from blocking in `Open`.
- [x] Inspect `host_argument_transaction_registry_wal_other_test.go`: deterministic regular-file replacement tests exist for WAL and snapshot opens, but no FIFO replacement test currently exercises the snapshot-open boundary.
- [x] Inspect `host_argument_transaction_registry_wal_unix_fallback_test.go`: it already covers FIFO replacement during snapshot-temp cleanup using `O_NONBLOCK`; that is a separate path and does not cover portable snapshot opening.
- [ ] Add a subprocess-bounded FIFO replacement regression for `openHostArgumentTransactionWALSnapshotWithHook` on a target using `host_argument_transaction_registry_wal_fs_other.go`; preserve the existing deterministic regular-file replacement test.
- [ ] Evaluate whether each remaining fallback target can use a platform-specific nonblocking/no-follow open primitive. Do not change the shared fallback to a platform-specific syscall without build-tag isolation and native target validation.
- Validation status: source/test inspection only; no Go 1.26 test or cross-build executed. CI/Actions remain excluded.

---

## 2026-12-28 — Refine fallback FIFO scope and existing test patterns

- [x] Recheck build constraints before generalizing the WAL snapshot finding: `host_argument_transaction_registry_wal_fs_other.go` is selected only when the target is not Linux, Windows, Darwin, FreeBSD, OpenBSD, NetBSD, DragonFly, AIX, or Solaris. Darwin/BSD/AIX/Solaris have dedicated descriptor-relative snapshot readers; the pathname fallback finding must not be attributed to those targets.
- [x] Confirm the recovery epoch reader fallback is broader (`!linux && !windows`) and therefore remains a separate, wider portability concern than the WAL snapshot fallback.
- [x] Inspect the existing Unix receipt-journal FIFO regression in `host_argument_transaction_mutation_receipt_read_other_unix_test.go`: it uses a bounded wait and opens a FIFO writer after timeout to release a potentially blocked reader before failing. This is a useful cleanup pattern, but it is not a subprocess hard-timeout test and does not exercise WAL/epoch snapshot paths.
- [x] Resolve the WAL `fs_other` target set using `go tool dist list` plus Go build-tag aliases: after Android→Linux, iOS→Darwin, and illumos→Solaris matching, the remaining targets are `js`, `plan9`, and `wasip1`. These do not provide a POSIX named-pipe test target; do not add an inapplicable FIFO regression to this fallback. Preserve deterministic regular-file replacement coverage instead.
- [ ] For the broader epoch fallback, split Unix-like targets from non-Unix targets if introducing `O_NONBLOCK|O_NOFOLLOW` via `x/sys/unix`; preserve a portable implementation for targets without those flags and state its limits.
- Validation status: build-tag and source inspection only; no Go 1.26 native test or cross-build executed. CI/Actions remain excluded.

---

## 2026-12-28 — Correct WAL fallback FIFO target assumptions

- [x] Use Bash `go tool dist list` and `go help buildconstraint` to resolve implicit GOOS aliases: Android also matches Linux, iOS also matches Darwin, and illumos also matches Solaris.
- [x] Derive the actual `host_argument_transaction_registry_wal_fs_other.go` target set from its build constraint: among the listed GOOS values, only `js`, `plan9`, and `wasip1` remain. The earlier suggestion to target illumos for this fallback was incorrect because illumos selects the Solaris implementation.
- [x] Correct the active queue: do not add a POSIX FIFO regression to the WAL `fs_other` target set. Keep its deterministic regular-file replacement coverage; prioritize FIFO tests for the broader epoch fallback only on Unix-like targets that can create named pipes.
- [ ] Split the epoch fallback by supported OS capability and add a FIFO-safe reader implementation for applicable Unix targets; retain an explicit conservative fallback for targets without the required open flags/APIs.
- Validation boundary: only Go toolchain metadata/build-tag resolution was run under local Go 1.23.2. No repository checkout, project test, cross-build, or production edit. Go 1.26 environment gate remains open; CI/Actions excluded.

---

## 2026-12-28 — Identify an existing Unix FIFO regression failure in receipt reading

- [x] Re-read `host_argument_transaction_mutation_receipt_read_other.go`: its `!linux` implementation performs `Lstat` followed by blocking `os.Open`, then validates descriptor identity. A FIFO substituted before/during the open can block before the later checks.
- [x] Re-read `host_argument_transaction_mutation_receipt_read_other_unix_test.go`: `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking` runs that reader against a FIFO and waits two seconds. On timeout it opens a writer to release the blocked reader, then calls `t.Fatal`. Thus the test is a failure detector, not evidence that the current reader passes; source inspection predicts a failure on FIFO-capable targets selecting the `!linux` reader.
- [x] Confirm the existing Unix test's target set (`aix || darwin || dragonfly || freebsd || netbsd || openbsd || solaris`) and that the repository already depends on `golang.org/x/sys/unix`. Existing Darwin/BSD/AIX/Solaris WAL implementations demonstrate descriptor-relative `openat` and nonblocking/no-follow flags on several of those targets, but do not by themselves prove every Unix target's exact API availability.
- [x] Reconfirm the Recovery Epoch fallback has the same Lstat-to-blocking-Open weakness, with broader `!linux && !windows` selection; its generic helper additionally caps the read at nine bytes only after open succeeds.
- [ ] Fix the Unix receipt reader with a platform-scoped nonblocking/no-follow open, validate regular-file type before reading, and retain the existing frame-size validation. Keep a separate conservative reader for targets without those primitives.
- [ ] Apply the same capability split to Recovery Epoch reader; use directory-relative open where supported and preserve the nine-byte bound.
- [ ] Run `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking`, receipt corruption/frame-boundary tests, and epoch symlink/FIFO/high-water tests natively on Go 1.26 for each affected target. Do not mark these tests passing from static inspection.
- Finding classification: deterministic source-level defect in the current Unix receipt reader/test contract; runtime test has not been executed in this environment. No production code changed in this review because no Go 1.26 checkout/native Unix runner is available. CI/Actions excluded.

---

## Latest source-review notes (2026-12-28)


### 2026-12-28 — Recheck Windows root-relative recovery-gate open and timeout coverage

- [x] Re-read `openWindowsRecoveryGateAtRoot`: it pins the verified root directory handle, uses relative `NtCreateFile` with `FILE_OPEN_REPARSE_POINT` and no delete sharing, then verifies the returned handle is a regular non-reparse disk file. Existing-entry handling is an exclusive `FILE_CREATE` followed by `FILE_OPEN` on the name-collision path; it does not block on the package-local semaphore while the OS lock is held.
- [x] Re-read `acquireHostArgumentTransactionMutationBatchRecoveryGateWithOpener`: local semaphore wait is context-selectable; the native open itself is synchronous and has no cancellation primitive in this wrapper; after open, cancellation is checked before attempting the nonblocking OS lock and again after lock/identity validation.
- [x] Confirm existing coverage includes root replacement rejection, regular gate creation, root-relative competing-process serialization, and injected opener/validation cancellation cleanup. The injected opener test does not establish cancellation of a blocked native `NtCreateFile` call.
- [x] Review conclusion: no deterministic source-level deadlock was established. The reported stack's `0s` elapsed time remains consistent with the suite-wide timeout firing as this test began. Do not add an async goroutine wrapper around the native open: without a cancellable kernel operation that could leak a blocked goroutine and file/root handles.
- [ ] Obtain isolated Go 1.26.5 Windows results for `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` and `TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary`; if the former still hangs, capture its own timeout stack and elapsed time before changing native gate behavior.
- Validation: GitHub source review only. No local checkout, Windows runtime, Go 1.26.5 execution, or cross-build was available in this session. CI/Actions remain excluded.


### 2026-12-28 — Verify ambiguous recovery-lease publication failure contract

- [x] Re-read `TestRecoveryLeaseAcquireUsesInjectedDirectorySyncBoundary` and the `Acquire` publication sequence. The existing contract intentionally returns no lease when the post-publication directory sync fails, while retaining the visible marker: the sync result is ambiguous, so the store must fail closed rather than silently roll back ownership state.
- [x] Confirm the regression test requires explicit, externally verified stale-owner cleanup before that marker can be reclaimed. This is deliberate crash-safety behavior, not an orphan that may be automatically deleted or a safe case for Acquire to return a lease alongside an error.
- [x] Confirm the epoch sync-failure regression separately consumes the uncertain epoch and ensures the next acquisition advances to the next value instead of reusing it.
- [ ] Keep native Go 1.26.5 execution of the lease publication, epoch high-water, and Windows takeover regressions as an open validation gate; source inspection does not establish runtime success.
- Validation: existing test and production source reviewed on GitHub; no code changed and no test executed in this session. CI/Actions remain excluded.


### 2026-12-28 — Bind lease release authorization to an intact stale-cleanup audit

- [x] Re-read the release path: when the active marker is absent, a lease object may complete release only after finding a verified stale-cleanup audit bound to the exact original marker digest and operation identity.
- [x] Add `TestRecoveryLeaseReleaseRejectsTamperedStaleCleanupAudit`: acquire a lease, perform explicitly verified stale cleanup, alter the persisted audit's marker digest, and assert that the old lease's `Release` fails with the stale-epoch error instead of accepting the altered evidence.
- [ ] Run this regression together with `TestVerifiedStaleLeaseCleanupWaitsForInFlightReceiptPublication`, `TestMutationBatchRecoveryLeaseReleaseRejectsUnexpectedMissingMarker`, and the two Windows takeover/fencing regressions on Go 1.26.5.
- Validation: test added by source update only; it has not been executed in this environment. No claim of test success. CI/Actions remain excluded.


### 2026-12-28 — Reject ambiguous stale-cleanup audit JSON

- [x] Re-read the cleanup-audit reader and compare its decoder with the lease-marker decoder. The marker decoder rejects duplicate keys, unknown fields, and trailing JSON, but cleanup audits used permissive `json.Unmarshal`, which silently accepts duplicate keys and unknown fields.
- [x] Add a dedicated strict cleanup-audit decoder. It rejects duplicate keys (including case-insensitive aliases accepted by encoding/json), non-object roots, trailing JSON, and unknown fields before returning audit evidence.
- [x] Route stale-cleanup audit verification through the strict decoder; malformed evidence now fails closed rather than being interpreted using encoding/json's last-key-wins behavior.
- [x] Add focused regressions for valid audit JSON, duplicate keys, case-insensitive duplicate aliases, unknown fields, and trailing JSON in the existing consolidated `host_argument_test.go`.
- [ ] Execute the focused decoder and stale-cleanup release regressions under Go 1.26.5, followed by the relevant lease tests and full package suite. This environment has no repository checkout and cannot run the required native Windows validation.
- Validation: source and test changes committed directly to `main`; no local Bash test was run. CI/Actions remain excluded.


### 2026-12-28 — Record Windows Recovery Lease Release timeout after publisher-error regression

- [x] Record the user-reported `go test ./... -json -timeout=300s` result: exit 1 after the five-minute package timeout, with `TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError` as the only reported active test.
- [x] Trace the supplied stack to `lease.Release()` -> `removeRecoveryEntryAtRoot` -> deferred `dir.Close()` -> Windows `CloseHandle` at `host_argument_transaction_recovery_lease_marker_root_windows.go:77`. The publisher callback and its injected error assertions occur before the deferred Release, so the evidence localizes the stall to cleanup after publication-error propagation, not to the publisher callback.
- [x] Inspect the Windows removal implementation: it opens a read-only child handle, verifies exact bytes and identity, reopens the same entry with DELETE access, marks that handle for deletion, closes the child handle, then returns through the directory-handle close defer. The stack alone does not establish whether the kernel close is blocked by pending deletion, a filesystem/filter driver, or another Windows handle interaction.
- [ ] Re-run `go test . -run '^TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError$' -count=1 -v -timeout=45s` on Go 1.26.5 Windows with an outer command timeout above 60 seconds, preserving the complete stack if it reproduces.
- [ ] Run the successful Windows root-relative marker removal regression `TestRecoveryLeaseMarkerRootReadAndRemove` independently. Do not use `TestRecoveryLeaseMarkerRootRemovalRejectsReplacedContents` as the unlink-path probe: it rejects changed bytes before reaching the delete operation and therefore cannot exercise the hanging successful-removal path. Then run the Release regression independently to distinguish low-level removal from lease lifecycle.
- [ ] Add narrowly scoped phase diagnostics or an injectable close boundary only after the isolated run confirms the exact blocking phase; do not weaken pinned-root deletion, skip closing handles, or change publisher error propagation as a speculative workaround.
- Validation: user-reported full-suite run failed by timeout; no local checkout or Windows runtime is available in the assistant execution container. No test pass is inferred. CI/Actions remain excluded.


### 2026-12-28 — Correct the Windows marker-removal isolation probe

- [x] Inspect the existing positive-path regression `TestRecoveryLeaseMarkerRootReadAndRemove`: it writes a marker, reads it, calls `removeRecoveryEntryAtRoot` with matching bytes, and verifies the entry is absent. This is the correct isolated probe for the successful unlink path.
- [x] Correct the prior diagnostic recommendation: `TestRecoveryLeaseMarkerRootRemovalRejectsReplacedContents` intentionally supplies mismatching expected bytes and returns before opening the DELETE handle or calling `NtSetInformationFile`; it cannot reproduce a hang at the directory-handle close after successful deletion.
- [ ] Run `go test . -run '^TestRecoveryLeaseMarkerRootReadAndRemove$' -count=1 -v -timeout=45s` on Go 1.26.5 Windows. If it times out at the same directory CloseHandle, the problem is in the low-level successful removal path and not specific to Lease.Release.
- [ ] If the positive low-level removal test passes, run `go test . -run '^TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError$' -count=1 -v -timeout=45s` and compare the Release path. Keep the outer shell/reply timeout above 60 seconds so the Go timeout stack is preserved.
- Validation: source/test inspection only; no local checkout or Windows runtime is available here. No tests executed. CI/Actions remain excluded.


### 2026-12-28 — Confirm the Go 1.26.5 Windows close boundary

- [x] Inspect the Go 1.26.5 Windows runtime source used by the reported toolchain. `internal/poll.(*FD).Close` decrements the descriptor reference and waits for destruction; `FD.destroy` unregisters the poller and calls `syscall.CloseHandle` for ordinary file handles. This is consistent with the supplied stack and confirms the observed block is inside the native handle-close call, not in the lease mutex, marker read, or Go file I/O path.
- [x] Re-check `removeRecoveryEntryAtRoot`: the read handle is explicitly closed before the delete-capable handle is opened; the delete-capable child handle is explicitly closed after the synchronous `NtSetInformationFile(FileDispositionInformation)` call; only then does the deferred parent directory handle close run. The source uses a synchronous child handle and validates the NTSTATUS/IO_STATUS_BLOCK, but source inspection cannot establish why the filesystem blocks while closing the parent handle.
- [ ] Use the positive-path test `TestRecoveryLeaseMarkerRootReadAndRemove` as the first Windows isolation run, then compare with `TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError`. If the positive-path test reproduces, add phase-level test instrumentation around directory open, child open/read/close, disposition call, delete-handle close, and parent close before changing production behavior.
- Validation: Go 1.26.5 runtime source and repository source inspected remotely; no project tests executed because this environment has no checkout or Windows runtime. No production change is justified yet. CI/Actions remain excluded.


### 2026-12-28 — Review Go os.File wrapping of native Windows directory handles

- [x] Trace the directory-handle construction in `openHostArgumentTransactionStoreDirectoryPlatform`: `CreateFile` returns a synchronous directory handle, `os.NewFile` wraps it, metadata and reparse-point checks run, and callers later pass `dir.Fd()` as `OBJECT_ATTRIBUTES.RootDirectory` to synchronous `NtCreateFile` calls.
- [x] Compare with Go 1.26.5 Windows `os.File.Fd` and `internal/poll.FD.Close/destroy`: `Fd` disassociates the handle from IOCP before exposing it; Close waits for FD destruction, which ultimately invokes `CloseHandle`. No project-owned asynchronous operation or outstanding read on the parent directory handle is apparent in the inspected removal path.
- [x] This reduces (but does not eliminate) the likelihood that an outstanding Go file-I/O operation is keeping the parent directory descriptor alive. It does not explain a native `CloseHandle` stall, and it is not sufficient evidence to change the handle wrapper or bypass `os.File.Close`.
- [ ] On the affected Windows host, run `TestRecoveryLeaseMarkerRootReadAndRemove` first. If it reproduces, instrument only the test path with phase logs immediately before/after directory open, child read close, DELETE-handle open, `NtSetInformationFile`, DELETE-handle close, and parent close. Capture whether the native call returns and whether the child entry is absent before the parent close.
- Validation: remote source review only; no Go tests executed. No production changes. CI/Actions excluded.


### 2026-12-28 — Corrected Windows os.File runtime interpretation

- [x] Inspect Go 1.26.5 `internal/syscall/windows.IsNonblock`: it queries `FileModeInformation` with `NtQueryInformationFile` and classifies handles carrying synchronous-I/O mode bits as blocking.
- [x] The project's directory `CreateFile` flags do not include `FILE_FLAG_OVERLAPPED`, and the native child opens explicitly request `FILE_SYNCHRONOUS_IO_NONALERT`. Therefore `os.NewFile` wraps these as blocking handles; subsequent `dir.Fd()` does not disassociate an IOCP association because the descriptor is not pollable/overlapped. Correct the earlier shorthand that implied this path necessarily disassociates IOCP.
- [x] Go's `os.NewFile` does perform the `IsNonblock` query during wrapping, but that occurs immediately after handle creation, before this path issues child operations. The supplied hang stack is later in `CloseHandle`; there is no evidence that the initial mode query is the reported blocking point.
- [ ] Keep the next experiment unchanged: run the positive-path `TestRecoveryLeaseMarkerRootReadAndRemove` on the affected Windows host; if it reproduces, collect phase logs around the native operations before making a production change.
- Validation: Go 1.26.5 source inspection and repository source inspection only; no project tests executed. No production changes. CI/Actions excluded.


### 2026-12-28 — Cross-path check of Windows pinned-directory close

- [x] Confirm the pinned root is opened by `CreateFile` with read-attributes, synchronize, list-directory, and add-file access, shared read/write/delete, and backup-semantics plus open-reparse-point flags. It is then checked for directory type, captured identity, and non-reparse status.
- [x] Compare the marker removal path with independent Windows code paths: `cleanupRecoveryTempsAtRootWithEnumerationHook`, `cleanupHostArgumentTransactionStoreOrphanTemps`, marker reads, marker publication, and directory sync all open the same pinned-root abstraction and close the resulting `os.File` handle. The temp cleanup and staging cleanup paths also perform child unlink operations before closing the root handle.
- [x] This indicates the observed parent-directory `CloseHandle` stall may be a shared pinned-directory-handle lifecycle issue rather than unique to marker removal. It is not proof: these paths may differ in filesystem state, access pattern, or whether the directory contains pending-delete entries.
- [x] The shared close path means a useful discriminating experiment should compare: (1) open/validate/close an otherwise idle pinned directory; (2) open/read/close a child then close the directory; (3) open DELETE child, mark delete, close child, then close directory. Keep each case in an isolated temporary directory and log before/after each close. This can be implemented as Windows-only tests using the existing helpers, without weakening production behavior.
- [ ] Do not change production handle flags or replace `os.File.Close` until the above cases run on the affected Windows filesystem. In particular, do not remove the parent close or ignore close errors.
- Validation: source inspection only; no Go tests executed. CI/Actions excluded.


### 2026-12-28 — Add isolated Windows pinned-directory close probes

- [x] Added Windows-only `TestWindowsPinnedDirectoryCloseStages` in the existing Windows platform test file, with three independent subtests: idle directory open/close; child open/read/close followed by parent close; and DELETE child open/disposition/close followed by parent close.
- [x] Each operation emits a `t.Log` stage marker. Run with `-v` and a bounded Go timeout to identify the last completed native-handle boundary if the affected host stalls.
- [x] The delete case verifies the child pathname is absent after the DELETE handle closes and before the parent directory close, separating namespace completion from the final parent-handle close.
- [ ] Execute on the affected Windows host before changing production handle behavior. Suggested command: `go test . -run '^TestWindowsPinnedDirectoryCloseStages$' -count=1 -v -timeout=60s`; keep the outer command timeout above 75 seconds so the Go timeout stack is retained.
- Validation: source edit only; no Windows runtime available in this environment. No Go tests claimed. CI/Actions excluded.


### 2026-12-28 — Avoid redundant Windows receipt-directory handle close after no-op sync

- [x] Triage the new Windows timeout in `TestMutationBatchReconcilesInOrderAndPersistsEachReceipt`: the stack reaches `FileHostArgumentTransactionMutationReceiptStore.Save -> syncRoot -> syncHostArgumentTransactionStoreDirectory -> dir.Close -> CloseHandle`.
- [x] Confirm Windows reports receipt directory-entry sync as unsupported and `syncWALSnapshotDirectory` is a no-op on `!unix`. The previous receipt `syncRoot` path nevertheless opened a verified directory handle solely to run that no-op and immediately close the handle.
- [x] Change the default receipt `syncRoot` path to skip this redundant open/close when `DirectorySyncSupported()` is false. The Save call sites reach this boundary only after journal reading/validation or publication through the verified pinned-directory path. Explicit injected `syncDirectory` callbacks retain their existing root-validation and error-propagation behavior; platforms with real directory sync retain the platform implementation.
- [x] Existing tests already cover observable injected sync failures, retry after ambiguous publication, directory-sync capability reporting, removed roots, and replacement directories. These paths were reviewed as regression coverage; they were not executed in this environment.
- [ ] Run the focused Windows regression first: `go test . -run '^(TestMutationBatchReconcilesInOrderAndPersistsEachReceipt|TestFileMutationReceiptStoreDirectorySyncCapabilityMatchesPlatformImplementation|TestFileMutationReceiptStoreReportsRemovedDirectory|TestFileMutationReceiptStoreRejectsBackingPathReplacedByFile|TestFileMutationReceiptStoreRejectsBackingDirectoryReplacedByDirectory)$' -count=1 -v -timeout=90s`. Then run the previously added `TestWindowsPinnedDirectoryCloseStages` separately to continue diagnosing the broader CloseHandle issue.
- Validation: remote source change and test-coverage review only. No Go tests executed; Windows runtime is unavailable in this environment. CI/Actions excluded.


### 2026-12-28 — Isolate Windows recovery-epoch child-handle close

- [x] Triage `TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion`: the new stack no longer points at receipt-directory sync. It stops in `readRecoveryEpochFileAtRecoveryRoot` at the deferred `file.Close()`, after the epoch file has been opened relative to the pinned recovery root, metadata-validated, and read.
- [x] Confirm the Windows epoch reader closes the child epoch file before the deferred parent directory handle. The reported stack identifies the child file's `CloseHandle`, not the receipt store's directory-sync path. The earlier receipt sync optimization therefore does not address this independent close boundary.
- [x] Extend `TestWindowsPinnedDirectoryCloseStages` with `read-recovery-epoch-through-pinned-root`, which writes a valid eight-byte epoch counter and invokes the exact production Windows reader. This complements the generic child-read/parent-close probe and isolates the epoch reader's complete open/validate/read/child-close/parent-close sequence.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root$' -count=1 -v -timeout=60s` on the affected Windows host. Compare with the existing `read-child-then-close-directory` subtest and capture the final stage.
- [ ] If the epoch-reader probe hangs, collect a second stack and filesystem/antivirus context before changing handle access flags or replacing `os.File.Close`. Do not skip closing the epoch handle: that would leak handles and weaken lifecycle guarantees.
- Validation: remote source inspection and Windows-only test addition; no Go tests executed here. CI/Actions excluded.


## 2026-12-28 — Record atomic host-boundary fencing regression pass

- [x] Record the user-reported Bash result under Go 1.26.5 Windows: `go test . -run '^TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary$' -count=1 -v -timeout=60s` passed with exit 0.
- [x] User-reported independent predecessor-lease test passed (exit 0): `go test . -run '^TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover$' -count=1 -v -timeout=60s`.

## 2026-12-28 — Record combined stale-owner fencing regressions pass

- [x] User-reported Go 1.26.5 Windows Bash result: `go test . -run '^(TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary|TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover)$' -count=1 -v -timeout=120s` passed (exit 0).
- [x] Both stale-owner regressions pass together in one package process, covering atomic Host-boundary fencing and predecessor lease rejection after takeover.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root$' -count=1 -v -timeout=60s` on the affected Windows host; capture the final `stage:` log.
- [ ] Re-run the full suite only after confirming local branch/worktree state and arranging an outer Bash timeout longer than the Go test timeout.
- Validation: user-reported local Bash test passed (exit 0); no test was run in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Propagate Windows Recovery Epoch close errors

- [x] Review the Windows Recovery Epoch reader against adjacent pinned-root readers and find that its two deferred `Close()` calls silently discarded errors.
- [x] Change the reader to use named return values and join child-file and parent-directory close failures into the returned error, preserving the child-before-parent close order and existing bounded read/identity checks.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root$' -count=1 -v -timeout=60s` on Go 1.26.5 Windows. This diagnostic is still needed to determine whether native `CloseHandle` blocks; propagating returned close errors does not fix or explain a blocking close.
- [ ] Run the focused Recovery Epoch reader, recovery lease reopen/retry, and Windows package regressions after the close-stage probe.
- Validation: source change committed; no Bash tests executed in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Propagate Unix epoch and receipt journal close errors

- [x] Review portable Unix Recovery Epoch and Receipt Journal readers after the Windows close-error hardening; both silently discarded file close failures, and the epoch reader also discarded pinned-root directory close failures.
- [x] Update the Unix Recovery Epoch reader to join file and directory close failures into its named return error while preserving descriptor-relative `openat`, `O_NOFOLLOW`, `O_NONBLOCK`, regular-file validation, and the nine-byte read bound.
- [x] Update the portable Unix Receipt Journal reader to join file close failures into its named return error while preserving `O_NOFOLLOW`, `O_NONBLOCK`, regular-file validation, and frame validation.
- [ ] Run Unix reader tests and cross-builds for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris with Go 1.26.5; no runtime or cross-build validation was available in the assistant environment.
- [ ] Run the Windows pinned-root close probe to determine whether the reported native `CloseHandle` block reproduces after the close-error propagation change.
- Validation: source changes committed; no Bash tests executed in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Complete close-error propagation across pinned Unix readers

- [x] Continue the Unix descriptor-reader audit: the transaction-store reader silently discarded both child-file and pinned-directory close failures; the Recovery Lease Marker root reader discarded its pinned-directory close failure; the descriptor-relative marker publisher discarded its pinned-directory close failure.
- [x] Join those close failures into named return errors with `errors.Join`, preserving existing read, validation, publication, and sync errors. The transaction-store reader retains child-before-parent close order.
- [ ] Run the portable Unix reader and recovery-marker regression suites and the seven-target Go 1.26.5 cross-build matrix; execution remains pending in the user's environment.
- Validation: source changes committed directly to `main`; no Bash tests or cross-builds executed in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Extend close-error handling to Linux readers and Unix marker removal

- [x] Audit Linux-specific Receipt Journal and Recovery Epoch readers; both still discarded child-file close errors despite the portable Unix equivalents being hardened.
- [x] Join Linux child-file close failures into returned errors while preserving `O_NOFOLLOW`, `O_NONBLOCK`, regular-file checks, frame validation, and the nine-byte epoch read bound.
- [x] Audit descriptor-relative Unix Recovery Lease Marker removal; it reported child descriptor errors but discarded the pinned root directory close failure. Join that failure into the removal result without changing unlink ordering or identity checks.
- [ ] Run Linux and portable Unix reader/marker regression tests under Go 1.26.5, then execute the AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris cross-build matrix.
- [ ] Run the Windows pinned-root Recovery Epoch close probe; this remains independent and unverified.
- Validation: three source changes committed directly to `main`; no local Bash tests or cross-builds executed in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Finish Linux Recovery Lease Marker reader/publisher close handling

- [x] Audit Linux-specific marker operations after the cross-platform reader changes. The pathname marker reader discarded its file close error; the pinned-root marker reader discarded both child-file and directory close errors; the publisher discarded directory close errors and deferred temp-file close failures on early exits.
- [x] Join close failures into named return errors for both Linux marker readers and the publisher. Track whether the temp file has already been explicitly closed so the deferred cleanup does not treat a second `Close` as a new failure; preserve the original explicit close error when it occurs.
- [x] Also harden the standalone Linux recovery-epoch counter reader to propagate its file close error.
- [ ] Run Linux marker/epoch/receipt regression tests and the full package suite under Go 1.26.5; no test execution occurred in the assistant environment.
- [ ] Run the Windows pinned-root epoch close probe and the seven supported Unix cross-builds; both remain pending.
- Validation: four Linux production files updated and verified on remote `main`; CI/Actions excluded.


## 2026-12-28 — Reassess Recovery Epoch close stall and Linux marker publisher cleanup

- [x] Reconfirm the active remote development ref is `main` at `23ac86a93715a984e2c3c1d2a646a1e82bc727db`; no other branch was selected or modified.
- [x] Inspect the Windows pinned-root Recovery Epoch reader after the reported full-suite timeout. Its child-file and parent-directory `Close()` failures are now joined into the returned error, but the calls remain synchronous; error propagation cannot resolve a `CloseHandle` that itself blocks. Keep the isolated `TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root` probe as a required diagnostic, and do not claim the timeout is fixed without its Windows Bash result.
- [x] Reinspect the Linux root-relative Recovery Lease Marker publisher: the temp file is synced and explicitly closed before no-replace `linkat`; deferred cleanup closes the temp file on early exits and joins close errors, then closes the pinned directory. Existing publication ordering and owner-preservation behavior remain unchanged.
- [x] Confirm the marker publisher's existing regression coverage remains consolidated in `host_argument_test.go`; no per-case test file was added.
- [ ] Obtain the isolated Windows Recovery Epoch close-stage result, then rerun the named reopen/retry regression and full Go 1.26.5 suite with an outer Bash timeout longer than the Go test timeout. The stale-owner pair passing does not cover this close-stage failure.
- [ ] Run the Linux/portable Unix reader and marker regressions plus the seven-target Unix cross-build matrix; source inspection is not a substitute for execution.
- Validation: remote source review only. No Bash test, cross-build, or local worktree inspection was available in this assistant environment; no test is marked passed from this review. CI/Actions remain intentionally excluded.


## 2026-12-28 — Reconcile reported receipt retry test with remote main

- [x] Recheck the latest remote `main` ref (`3210aa32a09572e945b0ad39fdb40dc41e3f126c`) before further edits; repository default branch and active branch remain `main`.
- [x] Inspect the complete remote `host_argument_test.go` and receipt-store implementation around directory-sync retry. Remote main contains `TestFileMutationReceiptStoreReopenResyncsPublishedReceiptAfterDirectorySyncFailure` and the idempotent `Save` path calls `syncRoot()` when the already-published receipt exactly matches.
- [x] The user-reported test name `TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion` is not present in the current remote main test source. Do not infer that the local failure has been fixed or that the test is obsolete: the earlier timed-out pull left the user's actual local branch/worktree status unverified, and the reported test may exist in local-only changes or a different checkout state.
- [ ] Before changing the receipt retry implementation or synchronizing code, obtain the user's current Bash `git status --short --branch`, `git rev-parse HEAD`, and the exact test source/result. Preserve any local modifications; do not reset, clean, or overwrite them.
- [ ] Once local/remote provenance is reconciled, inspect whether the reported recovery-lease-fenced retry path uses the same receipt store instance, a reopened store, or a different wrapper; verify the journal remains contiguous and exactly one version is published after sync retry.
- Validation: remote source inspection only. No Bash test was executed and no runtime result is inferred. CI/Actions remain excluded.


## 2026-12-28 — Correct receipt retry test inventory and narrow Windows close diagnosis

- [x] Correct the previous iteration's test-inventory statement: the current remote `main` does contain `TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion` in `host_argument_test.go` (around line 17603). The earlier claim that this test was absent was an inspection error; do not use that claim to explain the user's timeout.
- [x] Re-read the complete regression. It publishes Applying, injects a post-publication directory-sync failure for Applied, verifies the frame through a newly opened store, retries through the reopened store under the same live lease, and asserts the journal versions are exactly `[1 2]` plus a final successful reopen/load.
- [x] Re-read the Windows epoch reader and the Windows pinned-directory stage probe. The reader opens the pinned root, opens the child relative to it, reads at most nine bytes, then closes the child and parent via deferred `os.File.Close`; close errors are joined, but a synchronous close that does not return remains outside error handling.
- [x] The existing Windows probe separates idle directory close, child-read then child/parent close, production epoch-reader close path, and child-delete then parent close. Its logs can identify the last completed stage when run with `-v`.
- [ ] Obtain the exact Windows Bash output for `go test . -run '^TestWindowsPinnedDirectoryCloseStages$' -count=1 -v -timeout=60s`. Do not alter handle flags, close order, or replace the pinned-root reader speculatively before this stage evidence is available.
- [ ] Then rerun `go test . -run '^TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion$' -count=1 -v -timeout=120s`, followed by the full package suite with an outer Bash timeout longer than the Go timeout.
- Validation: remote source inspection only; no Bash tests or cross-builds executed. CI/Actions remain excluded.


## 2026-12-28 — Add stage-level callbacks to the Windows Recovery Epoch close probe

- [x] Keep the public/internal production entry point `readRecoveryEpochFileAtRecoveryRoot` behavior unchanged: it delegates to a private helper with both close callbacks bound to `os.File.Close`.
- [x] Extract the existing reader body into `readRecoveryEpochFileAtRecoveryRootWithClose`. It rejects missing close callbacks, preserves pinned-directory and relative-child opens, preserves the 9-byte read limit, joins close errors, and retains LIFO close order (child file first, parent directory second).
- [x] Upgrade the Windows `read-recovery-epoch-through-pinned-root` probe to log immediately before and after each real production close callback. The final log now distinguishes a child-handle close stall from a parent-directory close stall.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages$' -count=1 -v -timeout=60s` on the affected Windows Git Bash host and capture the last stage log.
- [ ] Run the focused receipt retry regression and then the full Go test suite after the Windows probe result is known.
- Validation: inspected the exact GitHub commit diffs and verified only the intended reader and Windows test files changed in these two code commits. No local Bash execution or Windows runtime validation is available in this session; do not mark the new probe as passed. CI/Actions remain excluded.


## 2026-12-28 — Verify Windows Recovery Epoch close-error aggregation

- [x] Add `TestWindowsRecoveryEpochReaderCloseErrors` alongside the existing Windows platform tests. It exercises the extracted reader with real file/directory handles and injected close errors, asserts both errors remain discoverable through `errors.Is`, and verifies strict child-before-parent close order.
- [x] Verify that the helper rejects a missing close callback before opening handles.
- [x] Correct import ordering and keep the stage-probe documentation attached to `TestWindowsPinnedDirectoryCloseStages` rather than the new test.
- [ ] Run `go test . -run '^(TestWindowsRecoveryEpochReaderCloseErrors|TestWindowsPinnedDirectoryCloseStages)$' -count=1 -v -timeout=90s` on Windows Git Bash. Then rerun the focused receipt retry regression and full package suite.
- Validation: reviewed the GitHub diffs for the test addition and tidy-up; no local Bash, gofmt, Windows runtime, or cross-build execution was available. Do not treat source inspection as a passing test. CI/Actions remain excluded.


## 2026-12-28 — Complete symmetric close-callback validation and retry local checkout

- [x] Extend `TestWindowsRecoveryEpochReaderCloseErrors` to reject both missing close callbacks (file and directory), covering the symmetric guard paths.
- [x] Verify the new test-only commit changes only `host_argument_platform_windows_test.go`.
- [ ] Execute the Windows close-stage and close-error tests on the affected Windows Git Bash host; the result is still required before changing native handle flags or close behavior.
- [ ] Rerun the focused receipt retry test and full Go suite after Windows diagnosis.
- Validation attempt: the available Linux shell reports Go 1.23.2, but an isolated shallow clone failed because this execution environment cannot resolve `github.com`. No local repository checkout was created, no Go tests were run, and no local user worktree was touched. GitHub remote inspection confirms `main` at `dacbdafabdae93e6d570294111e59e574377218c`. CI/Actions remain excluded.


## 2026-12-28 — Cover Windows Recovery Epoch child-open failure cleanup

- [x] Extend `TestWindowsRecoveryEpochReaderCloseErrors` with a missing-child case. The Windows NTSTATUS translation maps object-name/path-not-found to `os.ErrNotExist`, so the test asserts the original open failure and injected parent-directory close failure are both preserved via `errors.Is`.
- [x] Assert the file close callback is not invoked when the child handle was never opened, while the parent directory close callback still runs exactly once.
- [x] Review `windowsTransactionStoreNTStatusError` and the relative `NtCreateFile` error path to ground the not-exist assertion in the implementation.
- [ ] Run `go test . -run '^TestWindowsRecoveryEpochReaderCloseErrors$' -count=1 -v -timeout=60s` on Windows, then the pinned-directory stage probe, receipt retry regression, and full suite.
- Validation: remote diff/source inspection only. No local test or gofmt execution is available in this session; this test remains unverified until run on Windows. CI/Actions remain excluded.

## 2026-12-28 — Resume iteration and reconcile remote main with available Bash environment

- [x] Recheck the remote branch search for the repository: the matching development branch is `main`; no branch was created, switched, or modified during this inspection.
- [x] Recheck recent commits. Remote `main` is at `30113a453c6169d5fc0954dd79fb3bf8e72bcbcd` (`docs: record Windows epoch open cleanup coverage`), following the Windows Recovery Epoch child-open cleanup regression commit `edc98e634790604f9a9af9b45d6c86c1dbaef166`.
- [x] Re-read the active task ledger and the latest implementation notes. P001 remains the highest-priority active task; P002/P003/P004 remain implemented but not runtime-accepted.
- [x] Reinspect the Unix Recovery Epoch reader and its consolidated test file. Confirmed pinned-root identity validation, descriptor-relative `Openat`, `O_NOFOLLOW|O_NONBLOCK`, regular-file validation, a nine-byte read cap, and FIFO/symlink/boundary regression cases. This is source review, not execution evidence.
- [x] Reinspect the Unix Recovery Lease Marker removal path. Confirmed descriptor-relative opens and `Unlinkat`, plus the documented final same-name replacement window between identity recheck and unlink.
- [x] Reinspect the Windows Recovery Epoch reader and its close-error helper. Confirmed child-before-parent close order, joined close errors, callback validation, and the missing-child cleanup regression in the latest commit.
- [ ] Obtain the user's actual local `git status --short --branch` and `git rev-parse HEAD` after the earlier timed-out pull. The available execution container is at `/`, has no checkout of this repository, and therefore cannot establish the user's local worktree state.
- [ ] Run project tests and cross-builds under Go 1.26. The available Bash environment reports `go1.23.2 linux/amd64`, while `go.mod` requires Go 1.26; do not run or report project tests as valid under this incompatible toolchain.
- [ ] Continue P001 by reconciling the user's Go 1.26.5 Windows Git Bash checkout and collecting the exact targeted test output for the Windows close-stage probe, close-error regression, receipt retry regression, and full suite. Then continue the independent Unix runtime/cross-build acceptance for P002/P003/P004.
- Validation: Bash environment inspection confirmed no repository checkout and Go 1.23.2. Remote GitHub source/commit inspection only; no project test, gofmt, or cross-build was executed. No production source change is claimed. CI/Actions were not inspected.


## 2026-12-28 — Reject non-regular Unix recovery markers before reading

- [x] Reinspect the Unix direct marker reader, pinned-root marker reader, and pinned-root removal path after reviewing their special-file protections.
- [x] Found a validation-order defect: each path opened with `O_NONBLOCK` but performed a bounded read before checking the opened descriptor's file type. Although this prevents the usual FIFO open hang, it can still issue a read against a non-regular device before rejecting it.
- [x] Reorder all three paths to stat and validate the opened descriptor as a regular file (and, where applicable, the expected inode) before reading any bytes.
- [x] Preserve explicit file-close error propagation on every early return, including descriptor-stat failure and non-regular/replaced entries; use `errors.Join` so a nil close error is not formatted as a spurious wrapped error.
- [x] Reuse the existing Unix marker tests for regular files, symlinks, FIFOs, size bounds, and removal identity checks; no test file was added.
- [ ] Run the direct marker reader, root-relative marker reader, removal, and publication regressions on Go 1.26.5 for the affected Unix targets; then run the Unix cross-build matrix and the Windows suite.
- Validation: source-only change review. No local checkout is available and the current Bash environment has Go 1.23.2, so no project tests, gofmt, or cross-build were executed. Do not mark P004 complete until runtime acceptance succeeds. CI/Actions were not inspected.


## 2026-12-28 — Reject Linux recovery FIFO before quarantine read

- [x] Reinspect the Linux-specific `removeRecoveryEntryAtRoot` implementation, distinct from the portable Unix implementation updated in the previous iteration.
- [x] Found the same validation-order issue in the Linux quarantine path: it called `io.ReadAll` immediately after `file.Stat`, and only afterward checked `Mode().IsRegular()`. The descriptor was opened with `O_NONBLOCK`, so FIFO open was nonblocking, but a read was still attempted before rejecting the special file.
- [x] Move the regular-file check directly after descriptor stat and before any content read. Reject non-regular entries without reading, while closing both the child file and pinned directory and preserving both close errors with `errors.Join`.
- [x] Keep the existing Linux stale-marker FIFO regression in `host_argument_platform_linux_test.go`; it already verifies that stale cleanup rejects and preserves a FIFO entry. No new test file was created.
- [ ] Run the Linux stale-marker FIFO, same-content replacement/quarantine, and marker reader regressions on Go 1.26.5, then the full suite and Unix cross-build matrix.
- Validation: source review and GitHub commit only. No local repository checkout is available in this Bash environment; Go 1.23.2 does not satisfy the repository's Go 1.26 requirement. No tests, gofmt, or cross-builds were executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve close failures in the portable receipt journal reader

- [x] Reinspect Linux, Unix, and fallback receipt journal readers alongside their existing tests.
- [x] Confirm Linux and supported Unix readers already use named return errors and join deferred file-close failures into the returned error.
- [x] Found that the portable fallback reader (build constraint !linux && !aix && !darwin && !dragonfly && !freebsd && !netbsd && !openbsd && !solaris) used a bare defer file.Close(), silently discarding close failures on successful reads and on earlier error returns.
- [x] Change the fallback reader to named return values and join a contextual close error using errors.Join, preserving the primary read/stat/identity error while making close failures observable.
- [x] Keep the existing portable regular-file and directory-rejection tests in the current test file; no test-file fragmentation.
- [ ] Run portable reader tests on Go 1.26.5 for Windows and at least one other fallback target, then run the receipt journal regression group and full suite.
- Validation: source inspection and remote commit only. No local project checkout is available in this Bash environment; installed Go is 1.23.2 while the module requires Go 1.26. No tests, gofmt, or cross-builds were executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve portable recovery epoch reader close failures

- [x] Extend the cross-platform close-error audit from receipt journals to the shared recovery epoch counter reader.
- [x] Found the non-Linux recovery epoch reader used a bare defer file.Close(), discarding close failures after a successful read and when an earlier validation/read error was returned.
- [x] Use named return values and errors.Join with a contextual close error, preserving the primary operation error.
- [x] Keep existing recovery epoch reader tests and platform-specific tests; no test-file fragmentation.
- [ ] Run recovery epoch reader regressions on Go 1.26.5 across Linux, Windows, and a supported Unix target; run relevant receipt/recovery tests and full suite.
- Validation: source inspection and remote commit only. No local project checkout is available in this Bash environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. No tests, gofmt, or cross-builds were executed. CI/Actions were not inspected.


## 2026-12-28 — Validate fallback recovery epoch entry names

- [x] Compare recovery epoch entry-name validation across Linux, Windows, supported Unix, and portable fallback readers.
- [x] Found the fallback reader joined the caller-supplied name to the root without applying the shared single-entry-name validator used by the other platform implementations. A traversal or absolute path could therefore escape the intended recovery root.
- [x] Apply validateHostArgumentTransactionStoreEntryName before root validation and pathname construction.
- [x] Add fallback-build-tagged regression coverage for empty, dot, dot-dot, parent traversal, absolute path, and valid regular-file reads.
- [ ] Run the fallback reader tests on Go 1.26.5 for an applicable fallback target, plus Linux/Windows/Unix recovery epoch suites and full tests.
- Validation: source inspection and remote commits only. No local project checkout is available in this Bash environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. Tests, gofmt, and cross-builds were not executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve fallback transaction-store reader close failures

- [x] Audit the compatibility transaction-store reader after the receipt journal and recovery epoch close-error fixes.
- [x] Found both the opened entry handle and pinned directory handle were closed with bare deferred Close calls, discarding close failures on success and on early error returns.
- [x] Convert the limited reader to named returns and join contextual file-close and directory-close errors; defer order preserves entry-before-directory close.
- [x] Add fallback-build-tagged tests for regular-file reads, invalid/escaping names, and directory rejection.
- [ ] Run fallback reader tests on a supported fallback target with Go 1.26.5; run reader regressions for Linux, Windows, Unix, and full suite.
- Validation: remote source review and commits only. No local checkout is available in this environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. No tests, gofmt, or cross-builds were executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve portable transaction-store directory close failures

- [x] Audit non-Linux/non-Windows transaction-store directory lifecycle across open, enumeration, portable publication, and directory-sync preparation.
- [x] Found identity-check error paths and the enumeration/publication/sync helpers discarded directory-handle Close failures.
- [x] Join close errors with the primary identity/stat/read errors; make publication and sync preparation abort if the validated directory handle cannot be closed cleanly.
- [x] Keep the documented pathname check-to-use limitation unchanged; this change improves error observability and does not claim to remove portable races.
- [ ] Run applicable Unix and fallback-target directory/store tests on Go 1.26.5, followed by the full suite.
- Validation: remote source review and commit only. No local project checkout is available in this environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. Tests, gofmt, and cross-builds were not executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve fallback recovery epoch temp cleanup failures

- [x] Audit portable Recovery Epoch publication and failure cleanup.
- [x] Found the fallback cleanup closure discarded temporary-file Close and Remove errors on chmod/write/sync failures; rename failure also discarded removal errors.
- [x] Track close/publication state and join contextual close/removal failures into the named return error without double-closing an already-closed handle.
- [x] Preserve the published epoch when directory sync fails, report the sync failure explicitly, and avoid treating a post-rename file as an unpublished temp.
- [x] Add fallback-build-tagged regression coverage injecting directory-sync failure and checking the published epoch bytes and absence of leftover temp files.
- [ ] Run applicable Unix and fallback-target Recovery Epoch writer/reader suites on Go 1.26.5, then the full suite.
- Validation: remote source review and commits only. No local project checkout is available in this environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. Tests, gofmt, and cross-builds were not executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve recovery gate acquisition close failures

- [x] Verify the Recovery Epoch increment call site: `Acquire` holds the per-operation cross-process recovery gate from before the current-owner check through epoch allocation and marker publication, so concurrent acquisitions for the same operation are serialized; the writer is not independently callable as a lease-store transaction.
- [x] Audit recovery-gate acquisition failure paths and found opened gate handles were closed with ignored errors after context cancellation, lock failure, and identity validation failure.
- [x] Join contextual gate-file close failures with the primary acquisition error on every post-open failure path, including cancellation while waiting for the OS lock.
- [x] Re-fetch and inspect the modified acquisition function; no ignored `_ = file.Close()` remains in that function.
- [ ] Run recovery lease/gate regression tests and the full suite on Go 1.26.5. Fault-injected close-error coverage remains desirable if a deterministic close seam can be added without broadening production API surface.
- Validation: remote source review and commits only. No local project checkout is available in this environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. Tests, gofmt, and cross-builds were not executed. CI/Actions were not inspected.
 -count=1 -v -timeout=60s` (exit 0). This independently confirms the corrected stale-owner `Release()` expectation; it does not satisfy the full-suite, local worktree, Unix runtime, or cross-build acceptance gates.
- [ ] Run the isolated production Recovery Epoch reader close probe: `go test . -run '^TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root$' -count=1 -v -timeout=60s`; preserve the final stage log.
- [x] Harden the Windows Recovery Epoch reader's close-error handling: both child-file and parent-directory `Close()` failures are now joined into the returned error, matching adjacent pinned-root readers; close order remains child before parent.
- [x] Harden the Unix Recovery Epoch reader and portable Unix Receipt Journal reader to join child-file close failures into their returned errors; the Unix Epoch reader also reports pinned-root directory close failures. Child-before-parent close ordering and bounded reads are preserved.
- [x] Extend close-error propagation to the Unix transaction-store reader (child file and pinned directory), Recovery Lease Marker root reader (pinned directory), and descriptor-relative marker publisher (pinned directory).

## Active task ledger

| ID | Priority | Module | Status | Progress |
|---|---|---|---|---:|
| P001 | P1 | Local toolchain / Git validation | 部分解除阻塞 | 40% |
| P002 | P1 | Receipt Journal readers | 进行中 | 80% |
| P003 | P1 | Recovery Epoch reader | 进行中 | 80% |
| P004 | P1 | Recovery Lease Marker publish/read/removal | 进行中 | 91% |

- **P001 — Restore a verifiable local Go 1.26 Bash environment.** Goal: inspect the post-timeout local branch/worktree without overwriting user changes and execute project validation. Acceptance: local branch is confirmed as `main`; worktree ownership is understood; Go 1.26.5 is available; relevant tests and builds report real Bash exit codes. Go 1.26.5 is confirmed on the user's Windows host, but the local branch/worktree and full-suite result remain unreported. The assistant execution container is not a repository checkout and has Go 1.23.2 only.
- **P002 — Harden Receipt Journal reads on Unix.** Goal: reject symlink/special-file substitution without blocking while retaining bounded frame validation. Acceptance: Linux and portable Unix regular-file, symlink, FIFO, frame-boundary and corruption tests pass; Unix cross-builds pass. Implementation and regression tests are present; runtime validation remains outstanding.
- **P003 — Harden Recovery Epoch reads on Unix.** Goal: open the epoch entry relative to a verified directory descriptor, reject final-component symlinks and special files without blocking, and retain the nine-byte corruption-detection bound. Acceptance: regular-file, symlink, FIFO, nine-byte-bound and epoch high-water tests pass on supported Unix targets; cross-builds pass. Implementation and targeted regression tests are present; runtime validation remains outstanding.
- **P004 — Harden Recovery Lease Marker publication, reads, and removal on Unix.** Audit JSON is now decoded fail-closed: duplicate keys (including case-folded aliases), unknown fields, and trailing JSON are rejected; dedicated parser regressions added. Runtime acceptance remains outstanding. Goal: reject symlink and special-file substitution without blocking, retain the 64 KiB size cap, use pinned-root operations where the target API supports them, and preserve no-replace publication semantics. Acceptance: direct/root-relative publish, read, and removal tests cover regular files, symlinks, FIFOs, size bounds, same-content entry replacement, root replacement, and existing-final-name collisions; full Windows suite and Unix cross-builds pass. Darwin, DragonFly, FreeBSD, NetBSD, and OpenBSD use descriptor-relative `Linkat` publication. AIX and Solaris do not expose `Linkat` in `x/sys/unix v0.28.0`, so their publication remains on the existing path-based no-replace fallback; this is an explicit platform security limitation, not equivalent root-replacement protection. Unix removal still has a final same-name race between identity recheck and `unlinkat`; runtime validation remains outstanding.

Progress snapshot: 4 active tasks; 0 completed, 4 in progress; mean task progress 72.5%; most recent implementation iteration 2026-12-28. Progress is implementation-stage only; no task is marked complete until runtime acceptance tests pass.

## 2026-12-28 — Reconcile stale lease Release assertion with fencing contract

- [x] Record user-reported `go test ./... -json -timeout=300s` result: exit 1 after the 5-minute package timeout. `TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary` expected `owner1.Release()` to succeed after epoch 2 had superseded epoch 1, but production correctly returned `ErrHostArgumentTransactionMutationReceiptStaleEpoch`.
- [x] Cross-check `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover`, which already requires the predecessor's `Release()` to return the same stale-epoch error while preserving the successor marker. Updated the earlier atomic-host-boundary test to assert the same contract; no production fencing behavior was weakened.
- [x] User-reported Windows Go 1.26.5 Bash result: `go test . -run '^TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary$' -count=1 -v -timeout=60s` passed (exit 0).
- [ ] Re-run the full package suite with a test timeout comfortably above 5 minutes and an outer command timeout that also exceeds it. The user's command wrapper previously reported its own timeout at 5m15s, so a longer Go `-timeout` alone will not help unless the outer execution limit is raised too.
- [x] Review the Windows recovery-gate open path and the existing cancellation regressions. The production opener performs synchronous `NtCreateFile` before the caller's post-open context check; the cancellation-during-open test exercises a deliberately blocked injected opener, not a blocked native filesystem syscall. The reported stack identifies the syscall active at the package alarm, but because the test had just started (`0s`) it does not prove the native open itself hung. Do not alter gate semantics until the second test is run alone with a dedicated timeout and its own elapsed-time/stack evidence.
- Validation: test assertion change committed as `6670fe9`; no test execution occurred in the assistant environment.

## 2026-12-28 — Make Recovery Lease Marker publication platform-API aware

- [x] Audit the complete marker lifecycle after the read/remove hardening. Publication still used `publishRecoveryLeaseMarkerAtRootWithOps` with joined pathnames on every non-Linux/non-Windows Unix target, so the root could be replaced between validation and link creation.
- [x] Add a descriptor-relative Unix publisher for Darwin, DragonFly, FreeBSD, NetBSD, and OpenBSD. It opens and verifies the root directory, creates the private temp entry with `openat(O_CREAT|O_EXCL|O_NOFOLLOW)`, writes and syncs the inode, publishes with no-replace `Linkat`, unlinks the private name relative to the same directory descriptor, and syncs the directory when the platform reports support.
- [x] Narrow the `Linkat` implementation build constraint to the five targets that actually expose `unix.Linkat` in `golang.org/x/sys v0.28.0`.
- [x] Add an AIX/Solaris-specific publisher that retains the existing no-replace path-based fallback. Source inspection found `Openat` and `Unlinkat` declarations but no `Linkat` wrapper for AIX or Solaris in this dependency version; do not make unsupported API calls or claim equivalent root-path race protection on these two targets.
- [x] Add regression tests for successful publication, temp-name cleanup, existing final-name no-replace behavior, and rejection of a replaced root identity.
- [ ] Execute the marker publish/read/remove regressions, full Windows suite, and the seven-target Unix cross-build matrix under Go 1.26.5. The user's last reported command only confirmed `go version`; no project test result has been supplied for these commits.
- Security boundary: descriptor-relative publication is implemented only where `Linkat` is available. AIX/Solaris retain a documented pathname fallback. Descriptor-relative removal still has a final same-name replacement window before `unlinkat`. CI/Actions were not inspected.

## 2026-12-28 — Pin the Unix Recovery Lease Marker root during removals

- [x] Audit the removal path separately from the root-relative reader. The existing `removeRecoveryEntryAtRoot` lived in the generic `!linux && !windows` fallback and used joined pathnames plus `os.Remove`, so Unix root-path replacement could redirect the final unlink despite the newly pinned read path.
- [x] Narrow `host_argument_transaction_recovery_lease_marker_root_fallback.go` to non-Linux/non-Windows/non-listed-Unix targets.
- [x] Add `host_argument_transaction_recovery_lease_marker_remove_unix.go`. It opens and identity-checks the root directory, uses `openat` with `O_NOFOLLOW|O_NONBLOCK` to inspect the entry, verifies inode identity and exact bounded contents, revalidates the root pathname, reopens the entry relative to the pinned directory, and unlinks through `unlinkat`.
- [x] Add deterministic tests for a root replacement after the initial metadata check and a same-content entry replacement. The root replacement must not redirect deletion into the replacement directory; the same-content replacement must not be mistaken for the originally inspected inode.
- [x] Inspect `golang.org/x/sys v0.28.0` Unix syscall declarations: `Openat` and `Unlinkat` are declared for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris. This is source/API inspection only, not cross-compilation.
- [ ] Run the new removal regressions and the complete Unix reader/epoch/receipt test matrix with Go 1.26.5; run the full Windows suite and Unix cross-builds. No tests were executed by the assistant in this iteration.
- Security boundary: descriptor-relative `unlinkat` prevents root pathname replacement from redirecting the operation. A final same-name replacement can still race between the last identity check and `unlinkat`; this fallback therefore retains the trusted, owner-controlled recovery-directory assumption and does not claim an atomic inode-bound unlink. CI/Actions were not inspected.

## 2026-12-28 — Pin the Unix Recovery Lease Marker root during reads

- [x] Inspect the portable `readRecoveryLeaseMarkerAtRoot` path: it validated the root pathname and then reopened the marker by a joined pathname, leaving a root-directory replacement window between validation and entry open.
- [x] Remove the generic pathname-based root-read implementation from `host_argument_transaction_recovery_lease_marker_root_fallback.go` while retaining its portable removal fallback.
- [x] Add `host_argument_transaction_recovery_lease_marker_root_unix.go`: open the store directory, compare the opened directory identity to the expected root, then use `unix.Openat(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; reject non-regular files and retain the 64 KiB bound.
- [x] Preserve the pathname-based root-reader fallback for JS/WASI and other non-Linux/non-Windows/non-Unix targets in `host_argument_transaction_recovery_lease_marker_root_other.go`; the Unix split must not leave those build targets without an implementation.
- [x] Extend the existing Unix marker reader test file with root-relative regular-file, symlink, and FIFO cases; keep tests consolidated within the same module test file.
- [ ] Validate direct and root-relative marker tests on Go 1.26.5 for supported Unix targets and run the full Windows suite. No tests were executed by the assistant in this iteration.
- Verification boundary: implementation and regression tests are committed; compile/runtime success remains unverified. CI/Actions were not inspected.

## 2026-12-28 — Harden portable Unix Recovery Lease Marker reads

- [x] Record the user-reported toolchain: `go1.26.5 windows/amd64`. This confirms Go 1.26 is available on the user's Windows host; it does not establish that the full suite passed or that Unix cross-builds ran.
- [x] Inspect `host_argument_transaction_recovery_lease_marker_read_other.go`: its `Lstat` then `OpenFile` sequence lacked `O_NOFOLLOW` on Unix. A raced symlink could be followed; a raced FIFO was not covered by a portable Unix-specific regression.
- [x] Narrow the generic marker-reader build constraint so AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris select a dedicated Unix implementation while Windows retains the generic implementation.
- [x] Add `host_argument_transaction_recovery_lease_marker_read_unix.go`: preserve the invocation-scoped post-Lstat test hook and identity/size checks, but open with `unix.Open(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; inspect the opened descriptor and reject non-regular files before accepting up to 64 KiB.
- [x] Add `host_argument_transaction_recovery_lease_marker_read_unix_test.go` for exact/over-limit reads, symlink rejection, and FIFO nonblocking behavior.
- [ ] Run the Windows full suite under the user's Go 1.26.5 environment, then run Unix tests and the seven-target Unix cross-build matrix. No test command has been executed by the assistant in this iteration.
- Verification boundary: implementation and tests are committed; source inspection does not establish compilation or runtime success. CI/Actions were not inspected.

## 2026-12-28 — Fix duplicate portable receipt symlink test declaration

- [x] Record the user-reported `go test ./... -json -timeout=300s` compile failure: `TestPortableReceiptJournalReaderRejectsSymlink` was declared both in `host_argument_test.go` and `host_argument_transaction_mutation_receipt_read_other_test.go`; package compilation stopped before running tests (zero failing test cases).
- [x] Keep the existing cross-platform symlink regression in `host_argument_test.go` (it skips Linux, where the portable pathname reader is not used).
- [x] Remove only the duplicate declaration from `host_argument_transaction_mutation_receipt_read_other_test.go`; retain its regular-file and directory rejection coverage.
- [ ] Re-run `go test ./... -json -timeout=300s` under the project's Go 1.26 toolchain and inspect the full JSON output for subsequent compile/runtime failures. The fix is committed remotely, but no local Bash execution is available in this assistant container.
- Verification boundary: this resolves the specific duplicate symbol visible in the supplied compiler diagnostic by source inspection; it is not a test pass. CI/Actions were not inspected.

## 2026-12-28 — Harden portable Unix Recovery Epoch reads

- [x] Re-read the current portable epoch fallback and confirm it still performs pathname-based checks before a potentially blocking open; the fallback read cap is applied only after open succeeds.
- [x] Add `host_argument_transaction_mutation_batch_recovery_epoch_read_unix.go`: open the verified store directory, compare its descriptor identity with the expected root, then use `unix.Openat(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; reject non-regular descriptors before reading at most nine bytes.
- [x] Narrow `host_argument_transaction_mutation_batch_recovery_epoch_read_fallback.go` so the Unix implementation owns AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris targets while Linux and Windows keep their existing specialized implementations.
- [x] Add `host_argument_transaction_mutation_batch_recovery_epoch_read_unix_test.go` covering regular-file reads and the nine-byte bound, symlink rejection, and nonblocking FIFO rejection. The test uses the existing x/sys Unix dependency; no unrelated production abstraction was introduced.
- [ ] Run the new Unix epoch tests, receipt reader tests, epoch high-water/corruption tests, and Go 1.26 cross-builds on all affected targets. No Bash test command ran because this execution container has no checkout and only Go 1.23.2.
- Verification boundary: source edits were committed to `main`; implementation and tests have not been compiled or executed here. Do not report tests as passing. CI/Actions were not inspected.


## 2026-12-28 — Implement nonblocking Unix receipt journal open

- [x] Reconfirm `main` as the only branch used for this iteration. Existing non-main branches were left untouched.
- [x] Replace the Unix receipt-reader path's `Lstat` + blocking `os.Open` sequence with `unix.Open(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; inspect the opened descriptor and reject non-regular files before reading the bounded journal frame.
- [x] Scope the generic pathname reader to targets outside the Unix build-tag set, so Unix targets select the nonblocking implementation while Linux retains its existing specialized implementation.
- [x] Reuse the existing `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking` in `host_argument_transaction_mutation_receipt_read_other_unix_test.go`; no new test file was created.
- [ ] Run the FIFO regression, receipt frame/corruption tests, and cross-builds for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris using Go 1.26. The existing regression is present but has not been executed in this environment.
- [ ] Review whether the same portable fallback risk in Recovery Epoch warrants a corresponding capability split after receipt-reader validation.
- Verification boundary: source changes are committed; no Bash test, vet, or cross-build ran. Do not report the regression as passing. CI/Actions were not inspected.


## 2026-12-28 — Recheck remote main and strengthen stale-lease handoff evidence

- [x] Reconfirm the remote default branch is `main`; branch listing also shows an existing `test/gosub-three-level-loop-boundaries` branch. Leave it untouched; all ongoing work remains restricted to `main`. Latest reviewed code/test change remains `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`.
- [x] Inspect commit `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`: it strengthens `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` to require the precise `ErrHostArgumentTransactionMutationReceiptStaleEpoch` from the predecessor's `Release()`, and compares successor marker bytes before/after the stale release before validating the successor lease. This is test-only; no production behavior changed in that commit.
- [x] Re-read the updated integration test in `host_argument_test.go` and confirm its assertions cover durable receipt state/epoch, stale predecessor Save rejection, exact stale Release classification, byte-for-byte successor marker preservation, and successor lease validity.
- [ ] Execute `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` and adjacent lease lifecycle tests on Go 1.26 in the supported Bash environment. Source inspection is not a test pass.
- [ ] Keep the Go 1.26 environment gate open: this execution environment has Go 1.23.2, no repository checkout, and DNS resolution for `github.com` fails. A direct Bash `git ls-remote` attempt exited 128 with `Could not resolve host: github.com`; do not claim local Git status, tests, or commits.
- [ ] Resume with the active validation sequence above once a Go 1.26 checkout is available. Do not make production changes without a reproducible defect and runtime evidence.
- Verification boundary: no project test or vet command ran in this iteration. CI/Actions were not inspected.

---

## 2026-12-28 — Audit file-backed recovery lease release fencing

- [x] Recheck repository metadata: default branch is `main`; the remote branch listing contains `main` and an existing `test/gosub-three-level-loop-boundaries`. Do not create, switch to, modify, or delete the latter; this workflow remains on `main`.
- [x] Review `host_argument_transaction_mutation_batch_recovery_lease.go` acquisition and release paths. Acquisition checks for an existing marker before allocating a fencing epoch, allocates the epoch before marker publication, publishes with no-replace semantics, and syncs the directory before returning the lease.
- [x] Review `fileHostArgumentTransactionMutationBatchRecoveryLease.Release`: it serializes through the operation gate; distinguishes an unexpected missing marker from a same-call unlink awaiting directory-sync retry; validates a changed marker as a newer owner only when identity fields match and the successor epoch is greater; refuses to remove a changed marker; and marks the lease released only after directory sync succeeds.
- [x] Cross-check the existing takeover regression in `host_argument_test.go`: stale predecessor Release must return the stale-epoch sentinel, leave successor marker bytes unchanged, and leave the successor lease valid.
- [ ] Execute the takeover regression plus missing-marker, directory-sync retry, stale-cleanup audit, and concurrent Release lifecycle tests with Go 1.26. Static source review is not runtime verification.
- [ ] Environment gate remains open: this Bash environment has Go 1.23.2, no local checkout, and failed GitHub DNS resolution. No project test, vet, or build ran in this iteration.
- Review outcome: no reproducible production defect established; do not change lease implementation without runtime evidence. CI/Actions remain excluded.

---

## 2026-12-28 — Review fencing-epoch readers and platform implementations

- [x] Inspect the Linux epoch reader and writer in `host_argument_transaction_mutation_batch_recovery_epoch_read_linux.go` and `host_argument_transaction_mutation_batch_recovery_epoch_write_linux.go`. Directory-relative `openat` uses `O_NOFOLLOW|O_NONBLOCK`, verifies regular-file type before reading, and caps the counter read at nine bytes; publication stages and syncs the eight-byte counter before rename and directory sync.
- [x] Inspect Windows epoch reader: it opens relative to the verified store directory, rejects directory/reparse attributes and non-regular handles, and limits reads to nine bytes.
- [x] Identify an additional portable-fallback hardening target in `host_argument_transaction_mutation_batch_recovery_epoch_read_fallback.go` / `host_argument_transaction_mutation_batch_recovery_epoch_write_fallback.go`: the reader performs `Lstat` followed by blocking pathname `Open`, then `SameFile`; a hostile replacement with a FIFO between those calls can block before descriptor validation. The fallback does cap bytes after opening, but that does not prevent the open-time race.
- [ ] Add a deterministic, bounded regression for epoch-reader path replacement where supported, and evaluate a platform-safe nonblocking/no-follow fallback or explicitly document the residual race on platforms without such primitives. Do not claim the Lstat/Open check removes the race.
- [ ] Run epoch corruption, symlink, FIFO, and high-water persistence tests on native Go 1.26 targets, including the portable fallback target.
- Review outcome: Linux and Windows reader paths appear bounded and reject special files based on source inspection; portable fallback retains a check-to-open race. No production edit made because target-platform reproduction and validation are unavailable in this environment. CI/Actions remain excluded.

---

## 2026-12-28 — Tighten portable epoch-reader regression scope

- [x] Inspect the existing `TestRecoveryEpochReadUsesOpenedRootAndRejectsSymlink` and `TestRecoveryEpochReadRejectsReplacementRootIdentity` coverage in `host_argument_test.go`: they verify regular-file reads, symlink rejection, and replacement-root identity, but do not exercise FIFO/special-file substitution or the Lstat-to-open race.
- [x] Confirm the generic `readRecoveryEpochFile` implementation uses `os.Lstat`, then blocking `os.Open`, then descriptor `Stat`/`SameFile`, and only afterward performs a 9-byte bounded read. Therefore the size bound does not mitigate a FIFO blocking during `Open`.
- [x] Distinguish the platform paths: Linux and Windows route through their own descriptor-relative implementations; the `!linux && !windows` path delegates to the generic pathname reader. The concern is specifically the portable fallback and any other caller of the generic helper, not the Linux/Windows specialized reader.
- [ ] Add a fallback-target FIFO test that runs the reader in a subprocess with a hard timeout (avoid leaking a permanently blocked goroutine); include replacement-race coverage if a deterministic injection seam can be introduced without weakening production behavior.
- [ ] Decide per supported fallback OS whether a native nonblocking/no-follow implementation can be provided; otherwise document the residual race as a platform limitation rather than asserting that `Lstat`/`SameFile` closes it.
- Validation status: source inspection only; no Go 1.26 runtime tests or cross-builds executed in this environment. CI/Actions remain excluded.

---

## 2026-12-28 — Review portable WAL snapshot-open race coverage

- [x] Inspect the portable WAL fallback in `host_argument_transaction_registry_wal_fs_other.go`: `openHostArgumentTransactionWALSnapshotWithHook` performs `Lstat`, then blocking `os.Open`, then descriptor/path identity checks. As with the epoch fallback, the later `SameFile` checks cannot prevent a FIFO substituted between the first two operations from blocking in `Open`.
- [x] Inspect `host_argument_transaction_registry_wal_other_test.go`: deterministic regular-file replacement tests exist for WAL and snapshot opens, but no FIFO replacement test currently exercises the snapshot-open boundary.
- [x] Inspect `host_argument_transaction_registry_wal_unix_fallback_test.go`: it already covers FIFO replacement during snapshot-temp cleanup using `O_NONBLOCK`; that is a separate path and does not cover portable snapshot opening.
- [ ] Add a subprocess-bounded FIFO replacement regression for `openHostArgumentTransactionWALSnapshotWithHook` on a target using `host_argument_transaction_registry_wal_fs_other.go`; preserve the existing deterministic regular-file replacement test.
- [ ] Evaluate whether each remaining fallback target can use a platform-specific nonblocking/no-follow open primitive. Do not change the shared fallback to a platform-specific syscall without build-tag isolation and native target validation.
- Validation status: source/test inspection only; no Go 1.26 test or cross-build executed. CI/Actions remain excluded.

---

## 2026-12-28 — Refine fallback FIFO scope and existing test patterns

- [x] Recheck build constraints before generalizing the WAL snapshot finding: `host_argument_transaction_registry_wal_fs_other.go` is selected only when the target is not Linux, Windows, Darwin, FreeBSD, OpenBSD, NetBSD, DragonFly, AIX, or Solaris. Darwin/BSD/AIX/Solaris have dedicated descriptor-relative snapshot readers; the pathname fallback finding must not be attributed to those targets.
- [x] Confirm the recovery epoch reader fallback is broader (`!linux && !windows`) and therefore remains a separate, wider portability concern than the WAL snapshot fallback.
- [x] Inspect the existing Unix receipt-journal FIFO regression in `host_argument_transaction_mutation_receipt_read_other_unix_test.go`: it uses a bounded wait and opens a FIFO writer after timeout to release a potentially blocked reader before failing. This is a useful cleanup pattern, but it is not a subprocess hard-timeout test and does not exercise WAL/epoch snapshot paths.
- [x] Resolve the WAL `fs_other` target set using `go tool dist list` plus Go build-tag aliases: after Android→Linux, iOS→Darwin, and illumos→Solaris matching, the remaining targets are `js`, `plan9`, and `wasip1`. These do not provide a POSIX named-pipe test target; do not add an inapplicable FIFO regression to this fallback. Preserve deterministic regular-file replacement coverage instead.
- [ ] For the broader epoch fallback, split Unix-like targets from non-Unix targets if introducing `O_NONBLOCK|O_NOFOLLOW` via `x/sys/unix`; preserve a portable implementation for targets without those flags and state its limits.
- Validation status: build-tag and source inspection only; no Go 1.26 native test or cross-build executed. CI/Actions remain excluded.

---

## 2026-12-28 — Correct WAL fallback FIFO target assumptions

- [x] Use Bash `go tool dist list` and `go help buildconstraint` to resolve implicit GOOS aliases: Android also matches Linux, iOS also matches Darwin, and illumos also matches Solaris.
- [x] Derive the actual `host_argument_transaction_registry_wal_fs_other.go` target set from its build constraint: among the listed GOOS values, only `js`, `plan9`, and `wasip1` remain. The earlier suggestion to target illumos for this fallback was incorrect because illumos selects the Solaris implementation.
- [x] Correct the active queue: do not add a POSIX FIFO regression to the WAL `fs_other` target set. Keep its deterministic regular-file replacement coverage; prioritize FIFO tests for the broader epoch fallback only on Unix-like targets that can create named pipes.
- [ ] Split the epoch fallback by supported OS capability and add a FIFO-safe reader implementation for applicable Unix targets; retain an explicit conservative fallback for targets without the required open flags/APIs.
- Validation boundary: only Go toolchain metadata/build-tag resolution was run under local Go 1.23.2. No repository checkout, project test, cross-build, or production edit. Go 1.26 environment gate remains open; CI/Actions excluded.

---

## 2026-12-28 — Identify an existing Unix FIFO regression failure in receipt reading

- [x] Re-read `host_argument_transaction_mutation_receipt_read_other.go`: its `!linux` implementation performs `Lstat` followed by blocking `os.Open`, then validates descriptor identity. A FIFO substituted before/during the open can block before the later checks.
- [x] Re-read `host_argument_transaction_mutation_receipt_read_other_unix_test.go`: `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking` runs that reader against a FIFO and waits two seconds. On timeout it opens a writer to release the blocked reader, then calls `t.Fatal`. Thus the test is a failure detector, not evidence that the current reader passes; source inspection predicts a failure on FIFO-capable targets selecting the `!linux` reader.
- [x] Confirm the existing Unix test's target set (`aix || darwin || dragonfly || freebsd || netbsd || openbsd || solaris`) and that the repository already depends on `golang.org/x/sys/unix`. Existing Darwin/BSD/AIX/Solaris WAL implementations demonstrate descriptor-relative `openat` and nonblocking/no-follow flags on several of those targets, but do not by themselves prove every Unix target's exact API availability.
- [x] Reconfirm the Recovery Epoch fallback has the same Lstat-to-blocking-Open weakness, with broader `!linux && !windows` selection; its generic helper additionally caps the read at nine bytes only after open succeeds.
- [ ] Fix the Unix receipt reader with a platform-scoped nonblocking/no-follow open, validate regular-file type before reading, and retain the existing frame-size validation. Keep a separate conservative reader for targets without those primitives.
- [ ] Apply the same capability split to Recovery Epoch reader; use directory-relative open where supported and preserve the nine-byte bound.
- [ ] Run `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking`, receipt corruption/frame-boundary tests, and epoch symlink/FIFO/high-water tests natively on Go 1.26 for each affected target. Do not mark these tests passing from static inspection.
- Finding classification: deterministic source-level defect in the current Unix receipt reader/test contract; runtime test has not been executed in this environment. No production code changed in this review because no Go 1.26 checkout/native Unix runner is available. CI/Actions excluded.

---

## Latest source-review notes (2026-12-28)


### 2026-12-28 — Recheck Windows root-relative recovery-gate open and timeout coverage

- [x] Re-read `openWindowsRecoveryGateAtRoot`: it pins the verified root directory handle, uses relative `NtCreateFile` with `FILE_OPEN_REPARSE_POINT` and no delete sharing, then verifies the returned handle is a regular non-reparse disk file. Existing-entry handling is an exclusive `FILE_CREATE` followed by `FILE_OPEN` on the name-collision path; it does not block on the package-local semaphore while the OS lock is held.
- [x] Re-read `acquireHostArgumentTransactionMutationBatchRecoveryGateWithOpener`: local semaphore wait is context-selectable; the native open itself is synchronous and has no cancellation primitive in this wrapper; after open, cancellation is checked before attempting the nonblocking OS lock and again after lock/identity validation.
- [x] Confirm existing coverage includes root replacement rejection, regular gate creation, root-relative competing-process serialization, and injected opener/validation cancellation cleanup. The injected opener test does not establish cancellation of a blocked native `NtCreateFile` call.
- [x] Review conclusion: no deterministic source-level deadlock was established. The reported stack's `0s` elapsed time remains consistent with the suite-wide timeout firing as this test began. Do not add an async goroutine wrapper around the native open: without a cancellable kernel operation that could leak a blocked goroutine and file/root handles.
- [ ] Obtain isolated Go 1.26.5 Windows results for `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` and `TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary`; if the former still hangs, capture its own timeout stack and elapsed time before changing native gate behavior.
- Validation: GitHub source review only. No local checkout, Windows runtime, Go 1.26.5 execution, or cross-build was available in this session. CI/Actions remain excluded.


### 2026-12-28 — Verify ambiguous recovery-lease publication failure contract

- [x] Re-read `TestRecoveryLeaseAcquireUsesInjectedDirectorySyncBoundary` and the `Acquire` publication sequence. The existing contract intentionally returns no lease when the post-publication directory sync fails, while retaining the visible marker: the sync result is ambiguous, so the store must fail closed rather than silently roll back ownership state.
- [x] Confirm the regression test requires explicit, externally verified stale-owner cleanup before that marker can be reclaimed. This is deliberate crash-safety behavior, not an orphan that may be automatically deleted or a safe case for Acquire to return a lease alongside an error.
- [x] Confirm the epoch sync-failure regression separately consumes the uncertain epoch and ensures the next acquisition advances to the next value instead of reusing it.
- [ ] Keep native Go 1.26.5 execution of the lease publication, epoch high-water, and Windows takeover regressions as an open validation gate; source inspection does not establish runtime success.
- Validation: existing test and production source reviewed on GitHub; no code changed and no test executed in this session. CI/Actions remain excluded.


### 2026-12-28 — Bind lease release authorization to an intact stale-cleanup audit

- [x] Re-read the release path: when the active marker is absent, a lease object may complete release only after finding a verified stale-cleanup audit bound to the exact original marker digest and operation identity.
- [x] Add `TestRecoveryLeaseReleaseRejectsTamperedStaleCleanupAudit`: acquire a lease, perform explicitly verified stale cleanup, alter the persisted audit's marker digest, and assert that the old lease's `Release` fails with the stale-epoch error instead of accepting the altered evidence.
- [ ] Run this regression together with `TestVerifiedStaleLeaseCleanupWaitsForInFlightReceiptPublication`, `TestMutationBatchRecoveryLeaseReleaseRejectsUnexpectedMissingMarker`, and the two Windows takeover/fencing regressions on Go 1.26.5.
- Validation: test added by source update only; it has not been executed in this environment. No claim of test success. CI/Actions remain excluded.


### 2026-12-28 — Reject ambiguous stale-cleanup audit JSON

- [x] Re-read the cleanup-audit reader and compare its decoder with the lease-marker decoder. The marker decoder rejects duplicate keys, unknown fields, and trailing JSON, but cleanup audits used permissive `json.Unmarshal`, which silently accepts duplicate keys and unknown fields.
- [x] Add a dedicated strict cleanup-audit decoder. It rejects duplicate keys (including case-insensitive aliases accepted by encoding/json), non-object roots, trailing JSON, and unknown fields before returning audit evidence.
- [x] Route stale-cleanup audit verification through the strict decoder; malformed evidence now fails closed rather than being interpreted using encoding/json's last-key-wins behavior.
- [x] Add focused regressions for valid audit JSON, duplicate keys, case-insensitive duplicate aliases, unknown fields, and trailing JSON in the existing consolidated `host_argument_test.go`.
- [ ] Execute the focused decoder and stale-cleanup release regressions under Go 1.26.5, followed by the relevant lease tests and full package suite. This environment has no repository checkout and cannot run the required native Windows validation.
- Validation: source and test changes committed directly to `main`; no local Bash test was run. CI/Actions remain excluded.


### 2026-12-28 — Record Windows Recovery Lease Release timeout after publisher-error regression

- [x] Record the user-reported `go test ./... -json -timeout=300s` result: exit 1 after the five-minute package timeout, with `TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError` as the only reported active test.
- [x] Trace the supplied stack to `lease.Release()` -> `removeRecoveryEntryAtRoot` -> deferred `dir.Close()` -> Windows `CloseHandle` at `host_argument_transaction_recovery_lease_marker_root_windows.go:77`. The publisher callback and its injected error assertions occur before the deferred Release, so the evidence localizes the stall to cleanup after publication-error propagation, not to the publisher callback.
- [x] Inspect the Windows removal implementation: it opens a read-only child handle, verifies exact bytes and identity, reopens the same entry with DELETE access, marks that handle for deletion, closes the child handle, then returns through the directory-handle close defer. The stack alone does not establish whether the kernel close is blocked by pending deletion, a filesystem/filter driver, or another Windows handle interaction.
- [ ] Re-run `go test . -run '^TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError$' -count=1 -v -timeout=45s` on Go 1.26.5 Windows with an outer command timeout above 60 seconds, preserving the complete stack if it reproduces.
- [ ] Run the successful Windows root-relative marker removal regression `TestRecoveryLeaseMarkerRootReadAndRemove` independently. Do not use `TestRecoveryLeaseMarkerRootRemovalRejectsReplacedContents` as the unlink-path probe: it rejects changed bytes before reaching the delete operation and therefore cannot exercise the hanging successful-removal path. Then run the Release regression independently to distinguish low-level removal from lease lifecycle.
- [ ] Add narrowly scoped phase diagnostics or an injectable close boundary only after the isolated run confirms the exact blocking phase; do not weaken pinned-root deletion, skip closing handles, or change publisher error propagation as a speculative workaround.
- Validation: user-reported full-suite run failed by timeout; no local checkout or Windows runtime is available in the assistant execution container. No test pass is inferred. CI/Actions remain excluded.


### 2026-12-28 — Correct the Windows marker-removal isolation probe

- [x] Inspect the existing positive-path regression `TestRecoveryLeaseMarkerRootReadAndRemove`: it writes a marker, reads it, calls `removeRecoveryEntryAtRoot` with matching bytes, and verifies the entry is absent. This is the correct isolated probe for the successful unlink path.
- [x] Correct the prior diagnostic recommendation: `TestRecoveryLeaseMarkerRootRemovalRejectsReplacedContents` intentionally supplies mismatching expected bytes and returns before opening the DELETE handle or calling `NtSetInformationFile`; it cannot reproduce a hang at the directory-handle close after successful deletion.
- [ ] Run `go test . -run '^TestRecoveryLeaseMarkerRootReadAndRemove$' -count=1 -v -timeout=45s` on Go 1.26.5 Windows. If it times out at the same directory CloseHandle, the problem is in the low-level successful removal path and not specific to Lease.Release.
- [ ] If the positive low-level removal test passes, run `go test . -run '^TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError$' -count=1 -v -timeout=45s` and compare the Release path. Keep the outer shell/reply timeout above 60 seconds so the Go timeout stack is preserved.
- Validation: source/test inspection only; no local checkout or Windows runtime is available here. No tests executed. CI/Actions remain excluded.


### 2026-12-28 — Confirm the Go 1.26.5 Windows close boundary

- [x] Inspect the Go 1.26.5 Windows runtime source used by the reported toolchain. `internal/poll.(*FD).Close` decrements the descriptor reference and waits for destruction; `FD.destroy` unregisters the poller and calls `syscall.CloseHandle` for ordinary file handles. This is consistent with the supplied stack and confirms the observed block is inside the native handle-close call, not in the lease mutex, marker read, or Go file I/O path.
- [x] Re-check `removeRecoveryEntryAtRoot`: the read handle is explicitly closed before the delete-capable handle is opened; the delete-capable child handle is explicitly closed after the synchronous `NtSetInformationFile(FileDispositionInformation)` call; only then does the deferred parent directory handle close run. The source uses a synchronous child handle and validates the NTSTATUS/IO_STATUS_BLOCK, but source inspection cannot establish why the filesystem blocks while closing the parent handle.
- [ ] Use the positive-path test `TestRecoveryLeaseMarkerRootReadAndRemove` as the first Windows isolation run, then compare with `TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError`. If the positive-path test reproduces, add phase-level test instrumentation around directory open, child open/read/close, disposition call, delete-handle close, and parent close before changing production behavior.
- Validation: Go 1.26.5 runtime source and repository source inspected remotely; no project tests executed because this environment has no checkout or Windows runtime. No production change is justified yet. CI/Actions remain excluded.


### 2026-12-28 — Review Go os.File wrapping of native Windows directory handles

- [x] Trace the directory-handle construction in `openHostArgumentTransactionStoreDirectoryPlatform`: `CreateFile` returns a synchronous directory handle, `os.NewFile` wraps it, metadata and reparse-point checks run, and callers later pass `dir.Fd()` as `OBJECT_ATTRIBUTES.RootDirectory` to synchronous `NtCreateFile` calls.
- [x] Compare with Go 1.26.5 Windows `os.File.Fd` and `internal/poll.FD.Close/destroy`: `Fd` disassociates the handle from IOCP before exposing it; Close waits for FD destruction, which ultimately invokes `CloseHandle`. No project-owned asynchronous operation or outstanding read on the parent directory handle is apparent in the inspected removal path.
- [x] This reduces (but does not eliminate) the likelihood that an outstanding Go file-I/O operation is keeping the parent directory descriptor alive. It does not explain a native `CloseHandle` stall, and it is not sufficient evidence to change the handle wrapper or bypass `os.File.Close`.
- [ ] On the affected Windows host, run `TestRecoveryLeaseMarkerRootReadAndRemove` first. If it reproduces, instrument only the test path with phase logs immediately before/after directory open, child read close, DELETE-handle open, `NtSetInformationFile`, DELETE-handle close, and parent close. Capture whether the native call returns and whether the child entry is absent before the parent close.
- Validation: remote source review only; no Go tests executed. No production changes. CI/Actions excluded.


### 2026-12-28 — Corrected Windows os.File runtime interpretation

- [x] Inspect Go 1.26.5 `internal/syscall/windows.IsNonblock`: it queries `FileModeInformation` with `NtQueryInformationFile` and classifies handles carrying synchronous-I/O mode bits as blocking.
- [x] The project's directory `CreateFile` flags do not include `FILE_FLAG_OVERLAPPED`, and the native child opens explicitly request `FILE_SYNCHRONOUS_IO_NONALERT`. Therefore `os.NewFile` wraps these as blocking handles; subsequent `dir.Fd()` does not disassociate an IOCP association because the descriptor is not pollable/overlapped. Correct the earlier shorthand that implied this path necessarily disassociates IOCP.
- [x] Go's `os.NewFile` does perform the `IsNonblock` query during wrapping, but that occurs immediately after handle creation, before this path issues child operations. The supplied hang stack is later in `CloseHandle`; there is no evidence that the initial mode query is the reported blocking point.
- [ ] Keep the next experiment unchanged: run the positive-path `TestRecoveryLeaseMarkerRootReadAndRemove` on the affected Windows host; if it reproduces, collect phase logs around the native operations before making a production change.
- Validation: Go 1.26.5 source inspection and repository source inspection only; no project tests executed. No production changes. CI/Actions excluded.


### 2026-12-28 — Cross-path check of Windows pinned-directory close

- [x] Confirm the pinned root is opened by `CreateFile` with read-attributes, synchronize, list-directory, and add-file access, shared read/write/delete, and backup-semantics plus open-reparse-point flags. It is then checked for directory type, captured identity, and non-reparse status.
- [x] Compare the marker removal path with independent Windows code paths: `cleanupRecoveryTempsAtRootWithEnumerationHook`, `cleanupHostArgumentTransactionStoreOrphanTemps`, marker reads, marker publication, and directory sync all open the same pinned-root abstraction and close the resulting `os.File` handle. The temp cleanup and staging cleanup paths also perform child unlink operations before closing the root handle.
- [x] This indicates the observed parent-directory `CloseHandle` stall may be a shared pinned-directory-handle lifecycle issue rather than unique to marker removal. It is not proof: these paths may differ in filesystem state, access pattern, or whether the directory contains pending-delete entries.
- [x] The shared close path means a useful discriminating experiment should compare: (1) open/validate/close an otherwise idle pinned directory; (2) open/read/close a child then close the directory; (3) open DELETE child, mark delete, close child, then close directory. Keep each case in an isolated temporary directory and log before/after each close. This can be implemented as Windows-only tests using the existing helpers, without weakening production behavior.
- [ ] Do not change production handle flags or replace `os.File.Close` until the above cases run on the affected Windows filesystem. In particular, do not remove the parent close or ignore close errors.
- Validation: source inspection only; no Go tests executed. CI/Actions excluded.


### 2026-12-28 — Add isolated Windows pinned-directory close probes

- [x] Added Windows-only `TestWindowsPinnedDirectoryCloseStages` in the existing Windows platform test file, with three independent subtests: idle directory open/close; child open/read/close followed by parent close; and DELETE child open/disposition/close followed by parent close.
- [x] Each operation emits a `t.Log` stage marker. Run with `-v` and a bounded Go timeout to identify the last completed native-handle boundary if the affected host stalls.
- [x] The delete case verifies the child pathname is absent after the DELETE handle closes and before the parent directory close, separating namespace completion from the final parent-handle close.
- [ ] Execute on the affected Windows host before changing production handle behavior. Suggested command: `go test . -run '^TestWindowsPinnedDirectoryCloseStages$' -count=1 -v -timeout=60s`; keep the outer command timeout above 75 seconds so the Go timeout stack is retained.
- Validation: source edit only; no Windows runtime available in this environment. No Go tests claimed. CI/Actions excluded.


### 2026-12-28 — Avoid redundant Windows receipt-directory handle close after no-op sync

- [x] Triage the new Windows timeout in `TestMutationBatchReconcilesInOrderAndPersistsEachReceipt`: the stack reaches `FileHostArgumentTransactionMutationReceiptStore.Save -> syncRoot -> syncHostArgumentTransactionStoreDirectory -> dir.Close -> CloseHandle`.
- [x] Confirm Windows reports receipt directory-entry sync as unsupported and `syncWALSnapshotDirectory` is a no-op on `!unix`. The previous receipt `syncRoot` path nevertheless opened a verified directory handle solely to run that no-op and immediately close the handle.
- [x] Change the default receipt `syncRoot` path to skip this redundant open/close when `DirectorySyncSupported()` is false. The Save call sites reach this boundary only after journal reading/validation or publication through the verified pinned-directory path. Explicit injected `syncDirectory` callbacks retain their existing root-validation and error-propagation behavior; platforms with real directory sync retain the platform implementation.
- [x] Existing tests already cover observable injected sync failures, retry after ambiguous publication, directory-sync capability reporting, removed roots, and replacement directories. These paths were reviewed as regression coverage; they were not executed in this environment.
- [ ] Run the focused Windows regression first: `go test . -run '^(TestMutationBatchReconcilesInOrderAndPersistsEachReceipt|TestFileMutationReceiptStoreDirectorySyncCapabilityMatchesPlatformImplementation|TestFileMutationReceiptStoreReportsRemovedDirectory|TestFileMutationReceiptStoreRejectsBackingPathReplacedByFile|TestFileMutationReceiptStoreRejectsBackingDirectoryReplacedByDirectory)$' -count=1 -v -timeout=90s`. Then run the previously added `TestWindowsPinnedDirectoryCloseStages` separately to continue diagnosing the broader CloseHandle issue.
- Validation: remote source change and test-coverage review only. No Go tests executed; Windows runtime is unavailable in this environment. CI/Actions excluded.


### 2026-12-28 — Isolate Windows recovery-epoch child-handle close

- [x] Triage `TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion`: the new stack no longer points at receipt-directory sync. It stops in `readRecoveryEpochFileAtRecoveryRoot` at the deferred `file.Close()`, after the epoch file has been opened relative to the pinned recovery root, metadata-validated, and read.
- [x] Confirm the Windows epoch reader closes the child epoch file before the deferred parent directory handle. The reported stack identifies the child file's `CloseHandle`, not the receipt store's directory-sync path. The earlier receipt sync optimization therefore does not address this independent close boundary.
- [x] Extend `TestWindowsPinnedDirectoryCloseStages` with `read-recovery-epoch-through-pinned-root`, which writes a valid eight-byte epoch counter and invokes the exact production Windows reader. This complements the generic child-read/parent-close probe and isolates the epoch reader's complete open/validate/read/child-close/parent-close sequence.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root$' -count=1 -v -timeout=60s` on the affected Windows host. Compare with the existing `read-child-then-close-directory` subtest and capture the final stage.
- [ ] If the epoch-reader probe hangs, collect a second stack and filesystem/antivirus context before changing handle access flags or replacing `os.File.Close`. Do not skip closing the epoch handle: that would leak handles and weaken lifecycle guarantees.
- Validation: remote source inspection and Windows-only test addition; no Go tests executed here. CI/Actions excluded.
 -count=1 -v -timeout=60s` passed (exit 0). This confirms the corrected stale-owner atomic-host-boundary regression passes independently; it does not validate the full package or the other test that appeared in the earlier timeout stack.
- [ ] Run `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` independently under Go 1.26.5 Windows, then run it together with `TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary`. The second reported test previously appeared in the timeout stack with `(0s)` elapsed and was inside the Windows gate-open syscall when the package-wide 5-minute alarm fired. The report does not establish an isolated hang; use a dedicated timeout before diagnosing a gate deadlock.
- [ ] Re-run the full package suite with a test timeout comfortably above 5 minutes and an outer command timeout that also exceeds it. The user's command wrapper currently reports its own timeout at 5m15s, so a longer Go `-timeout` alone will not help unless the outer execution limit is raised too.
- [x] Review the Windows recovery-gate open path and the existing cancellation regressions. The production opener performs synchronous `NtCreateFile` before the caller's post-open context check; the cancellation-during-open test exercises a deliberately blocked injected opener, not a blocked native filesystem syscall. The reported stack identifies the syscall active at the package alarm, but because the test had just started (`0s`) it does not prove the native open itself hung. Do not alter gate semantics until the second test is run alone with a dedicated timeout and its own elapsed-time/stack evidence.
- Validation: test assertion change committed as `6670fe9`; no test execution occurred in the assistant environment.

## 2026-12-28 — Make Recovery Lease Marker publication platform-API aware

- [x] Audit the complete marker lifecycle after the read/remove hardening. Publication still used `publishRecoveryLeaseMarkerAtRootWithOps` with joined pathnames on every non-Linux/non-Windows Unix target, so the root could be replaced between validation and link creation.
- [x] Add a descriptor-relative Unix publisher for Darwin, DragonFly, FreeBSD, NetBSD, and OpenBSD. It opens and verifies the root directory, creates the private temp entry with `openat(O_CREAT|O_EXCL|O_NOFOLLOW)`, writes and syncs the inode, publishes with no-replace `Linkat`, unlinks the private name relative to the same directory descriptor, and syncs the directory when the platform reports support.
- [x] Narrow the `Linkat` implementation build constraint to the five targets that actually expose `unix.Linkat` in `golang.org/x/sys v0.28.0`.
- [x] Add an AIX/Solaris-specific publisher that retains the existing no-replace path-based fallback. Source inspection found `Openat` and `Unlinkat` declarations but no `Linkat` wrapper for AIX or Solaris in this dependency version; do not make unsupported API calls or claim equivalent root-path race protection on these two targets.
- [x] Add regression tests for successful publication, temp-name cleanup, existing final-name no-replace behavior, and rejection of a replaced root identity.
- [ ] Execute the marker publish/read/remove regressions, full Windows suite, and the seven-target Unix cross-build matrix under Go 1.26.5. The user's last reported command only confirmed `go version`; no project test result has been supplied for these commits.
- Security boundary: descriptor-relative publication is implemented only where `Linkat` is available. AIX/Solaris retain a documented pathname fallback. Descriptor-relative removal still has a final same-name replacement window before `unlinkat`. CI/Actions were not inspected.

## 2026-12-28 — Pin the Unix Recovery Lease Marker root during removals

- [x] Audit the removal path separately from the root-relative reader. The existing `removeRecoveryEntryAtRoot` lived in the generic `!linux && !windows` fallback and used joined pathnames plus `os.Remove`, so Unix root-path replacement could redirect the final unlink despite the newly pinned read path.
- [x] Narrow `host_argument_transaction_recovery_lease_marker_root_fallback.go` to non-Linux/non-Windows/non-listed-Unix targets.
- [x] Add `host_argument_transaction_recovery_lease_marker_remove_unix.go`. It opens and identity-checks the root directory, uses `openat` with `O_NOFOLLOW|O_NONBLOCK` to inspect the entry, verifies inode identity and exact bounded contents, revalidates the root pathname, reopens the entry relative to the pinned directory, and unlinks through `unlinkat`.
- [x] Add deterministic tests for a root replacement after the initial metadata check and a same-content entry replacement. The root replacement must not redirect deletion into the replacement directory; the same-content replacement must not be mistaken for the originally inspected inode.
- [x] Inspect `golang.org/x/sys v0.28.0` Unix syscall declarations: `Openat` and `Unlinkat` are declared for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris. This is source/API inspection only, not cross-compilation.
- [ ] Run the new removal regressions and the complete Unix reader/epoch/receipt test matrix with Go 1.26.5; run the full Windows suite and Unix cross-builds. No tests were executed by the assistant in this iteration.
- Security boundary: descriptor-relative `unlinkat` prevents root pathname replacement from redirecting the operation. A final same-name replacement can still race between the last identity check and `unlinkat`; this fallback therefore retains the trusted, owner-controlled recovery-directory assumption and does not claim an atomic inode-bound unlink. CI/Actions were not inspected.

## 2026-12-28 — Pin the Unix Recovery Lease Marker root during reads

- [x] Inspect the portable `readRecoveryLeaseMarkerAtRoot` path: it validated the root pathname and then reopened the marker by a joined pathname, leaving a root-directory replacement window between validation and entry open.
- [x] Remove the generic pathname-based root-read implementation from `host_argument_transaction_recovery_lease_marker_root_fallback.go` while retaining its portable removal fallback.
- [x] Add `host_argument_transaction_recovery_lease_marker_root_unix.go`: open the store directory, compare the opened directory identity to the expected root, then use `unix.Openat(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; reject non-regular files and retain the 64 KiB bound.
- [x] Preserve the pathname-based root-reader fallback for JS/WASI and other non-Linux/non-Windows/non-Unix targets in `host_argument_transaction_recovery_lease_marker_root_other.go`; the Unix split must not leave those build targets without an implementation.
- [x] Extend the existing Unix marker reader test file with root-relative regular-file, symlink, and FIFO cases; keep tests consolidated within the same module test file.
- [ ] Validate direct and root-relative marker tests on Go 1.26.5 for supported Unix targets and run the full Windows suite. No tests were executed by the assistant in this iteration.
- Verification boundary: implementation and regression tests are committed; compile/runtime success remains unverified. CI/Actions were not inspected.

## 2026-12-28 — Harden portable Unix Recovery Lease Marker reads

- [x] Record the user-reported toolchain: `go1.26.5 windows/amd64`. This confirms Go 1.26 is available on the user's Windows host; it does not establish that the full suite passed or that Unix cross-builds ran.
- [x] Inspect `host_argument_transaction_recovery_lease_marker_read_other.go`: its `Lstat` then `OpenFile` sequence lacked `O_NOFOLLOW` on Unix. A raced symlink could be followed; a raced FIFO was not covered by a portable Unix-specific regression.
- [x] Narrow the generic marker-reader build constraint so AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris select a dedicated Unix implementation while Windows retains the generic implementation.
- [x] Add `host_argument_transaction_recovery_lease_marker_read_unix.go`: preserve the invocation-scoped post-Lstat test hook and identity/size checks, but open with `unix.Open(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; inspect the opened descriptor and reject non-regular files before accepting up to 64 KiB.
- [x] Add `host_argument_transaction_recovery_lease_marker_read_unix_test.go` for exact/over-limit reads, symlink rejection, and FIFO nonblocking behavior.
- [ ] Run the Windows full suite under the user's Go 1.26.5 environment, then run Unix tests and the seven-target Unix cross-build matrix. No test command has been executed by the assistant in this iteration.
- Verification boundary: implementation and tests are committed; source inspection does not establish compilation or runtime success. CI/Actions were not inspected.

## 2026-12-28 — Fix duplicate portable receipt symlink test declaration

- [x] Record the user-reported `go test ./... -json -timeout=300s` compile failure: `TestPortableReceiptJournalReaderRejectsSymlink` was declared both in `host_argument_test.go` and `host_argument_transaction_mutation_receipt_read_other_test.go`; package compilation stopped before running tests (zero failing test cases).
- [x] Keep the existing cross-platform symlink regression in `host_argument_test.go` (it skips Linux, where the portable pathname reader is not used).
- [x] Remove only the duplicate declaration from `host_argument_transaction_mutation_receipt_read_other_test.go`; retain its regular-file and directory rejection coverage.
- [ ] Re-run `go test ./... -json -timeout=300s` under the project's Go 1.26 toolchain and inspect the full JSON output for subsequent compile/runtime failures. The fix is committed remotely, but no local Bash execution is available in this assistant container.
- Verification boundary: this resolves the specific duplicate symbol visible in the supplied compiler diagnostic by source inspection; it is not a test pass. CI/Actions were not inspected.

## 2026-12-28 — Harden portable Unix Recovery Epoch reads

- [x] Re-read the current portable epoch fallback and confirm it still performs pathname-based checks before a potentially blocking open; the fallback read cap is applied only after open succeeds.
- [x] Add `host_argument_transaction_mutation_batch_recovery_epoch_read_unix.go`: open the verified store directory, compare its descriptor identity with the expected root, then use `unix.Openat(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; reject non-regular descriptors before reading at most nine bytes.
- [x] Narrow `host_argument_transaction_mutation_batch_recovery_epoch_read_fallback.go` so the Unix implementation owns AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris targets while Linux and Windows keep their existing specialized implementations.
- [x] Add `host_argument_transaction_mutation_batch_recovery_epoch_read_unix_test.go` covering regular-file reads and the nine-byte bound, symlink rejection, and nonblocking FIFO rejection. The test uses the existing x/sys Unix dependency; no unrelated production abstraction was introduced.
- [ ] Run the new Unix epoch tests, receipt reader tests, epoch high-water/corruption tests, and Go 1.26 cross-builds on all affected targets. No Bash test command ran because this execution container has no checkout and only Go 1.23.2.
- Verification boundary: source edits were committed to `main`; implementation and tests have not been compiled or executed here. Do not report tests as passing. CI/Actions were not inspected.


## 2026-12-28 — Implement nonblocking Unix receipt journal open

- [x] Reconfirm `main` as the only branch used for this iteration. Existing non-main branches were left untouched.
- [x] Replace the Unix receipt-reader path's `Lstat` + blocking `os.Open` sequence with `unix.Open(O_RDONLY|O_CLOEXEC|O_NOFOLLOW|O_NONBLOCK)`; inspect the opened descriptor and reject non-regular files before reading the bounded journal frame.
- [x] Scope the generic pathname reader to targets outside the Unix build-tag set, so Unix targets select the nonblocking implementation while Linux retains its existing specialized implementation.
- [x] Reuse the existing `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking` in `host_argument_transaction_mutation_receipt_read_other_unix_test.go`; no new test file was created.
- [ ] Run the FIFO regression, receipt frame/corruption tests, and cross-builds for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris using Go 1.26. The existing regression is present but has not been executed in this environment.
- [ ] Review whether the same portable fallback risk in Recovery Epoch warrants a corresponding capability split after receipt-reader validation.
- Verification boundary: source changes are committed; no Bash test, vet, or cross-build ran. Do not report the regression as passing. CI/Actions were not inspected.


## 2026-12-28 — Recheck remote main and strengthen stale-lease handoff evidence

- [x] Reconfirm the remote default branch is `main`; branch listing also shows an existing `test/gosub-three-level-loop-boundaries` branch. Leave it untouched; all ongoing work remains restricted to `main`. Latest reviewed code/test change remains `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`.
- [x] Inspect commit `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`: it strengthens `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` to require the precise `ErrHostArgumentTransactionMutationReceiptStaleEpoch` from the predecessor's `Release()`, and compares successor marker bytes before/after the stale release before validating the successor lease. This is test-only; no production behavior changed in that commit.
- [x] Re-read the updated integration test in `host_argument_test.go` and confirm its assertions cover durable receipt state/epoch, stale predecessor Save rejection, exact stale Release classification, byte-for-byte successor marker preservation, and successor lease validity.
- [ ] Execute `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` and adjacent lease lifecycle tests on Go 1.26 in the supported Bash environment. Source inspection is not a test pass.
- [ ] Keep the Go 1.26 environment gate open: this execution environment has Go 1.23.2, no repository checkout, and DNS resolution for `github.com` fails. A direct Bash `git ls-remote` attempt exited 128 with `Could not resolve host: github.com`; do not claim local Git status, tests, or commits.
- [ ] Resume with the active validation sequence above once a Go 1.26 checkout is available. Do not make production changes without a reproducible defect and runtime evidence.
- Verification boundary: no project test or vet command ran in this iteration. CI/Actions were not inspected.

---

## 2026-12-28 — Audit file-backed recovery lease release fencing

- [x] Recheck repository metadata: default branch is `main`; the remote branch listing contains `main` and an existing `test/gosub-three-level-loop-boundaries`. Do not create, switch to, modify, or delete the latter; this workflow remains on `main`.
- [x] Review `host_argument_transaction_mutation_batch_recovery_lease.go` acquisition and release paths. Acquisition checks for an existing marker before allocating a fencing epoch, allocates the epoch before marker publication, publishes with no-replace semantics, and syncs the directory before returning the lease.
- [x] Review `fileHostArgumentTransactionMutationBatchRecoveryLease.Release`: it serializes through the operation gate; distinguishes an unexpected missing marker from a same-call unlink awaiting directory-sync retry; validates a changed marker as a newer owner only when identity fields match and the successor epoch is greater; refuses to remove a changed marker; and marks the lease released only after directory sync succeeds.
- [x] Cross-check the existing takeover regression in `host_argument_test.go`: stale predecessor Release must return the stale-epoch sentinel, leave successor marker bytes unchanged, and leave the successor lease valid.
- [ ] Execute the takeover regression plus missing-marker, directory-sync retry, stale-cleanup audit, and concurrent Release lifecycle tests with Go 1.26. Static source review is not runtime verification.
- [ ] Environment gate remains open: this Bash environment has Go 1.23.2, no local checkout, and failed GitHub DNS resolution. No project test, vet, or build ran in this iteration.
- Review outcome: no reproducible production defect established; do not change lease implementation without runtime evidence. CI/Actions remain excluded.

---

## 2026-12-28 — Review fencing-epoch readers and platform implementations

- [x] Inspect the Linux epoch reader and writer in `host_argument_transaction_mutation_batch_recovery_epoch_read_linux.go` and `host_argument_transaction_mutation_batch_recovery_epoch_write_linux.go`. Directory-relative `openat` uses `O_NOFOLLOW|O_NONBLOCK`, verifies regular-file type before reading, and caps the counter read at nine bytes; publication stages and syncs the eight-byte counter before rename and directory sync.
- [x] Inspect Windows epoch reader: it opens relative to the verified store directory, rejects directory/reparse attributes and non-regular handles, and limits reads to nine bytes.
- [x] Identify an additional portable-fallback hardening target in `host_argument_transaction_mutation_batch_recovery_epoch_read_fallback.go` / `host_argument_transaction_mutation_batch_recovery_epoch_write_fallback.go`: the reader performs `Lstat` followed by blocking pathname `Open`, then `SameFile`; a hostile replacement with a FIFO between those calls can block before descriptor validation. The fallback does cap bytes after opening, but that does not prevent the open-time race.
- [ ] Add a deterministic, bounded regression for epoch-reader path replacement where supported, and evaluate a platform-safe nonblocking/no-follow fallback or explicitly document the residual race on platforms without such primitives. Do not claim the Lstat/Open check removes the race.
- [ ] Run epoch corruption, symlink, FIFO, and high-water persistence tests on native Go 1.26 targets, including the portable fallback target.
- Review outcome: Linux and Windows reader paths appear bounded and reject special files based on source inspection; portable fallback retains a check-to-open race. No production edit made because target-platform reproduction and validation are unavailable in this environment. CI/Actions remain excluded.

---

## 2026-12-28 — Tighten portable epoch-reader regression scope

- [x] Inspect the existing `TestRecoveryEpochReadUsesOpenedRootAndRejectsSymlink` and `TestRecoveryEpochReadRejectsReplacementRootIdentity` coverage in `host_argument_test.go`: they verify regular-file reads, symlink rejection, and replacement-root identity, but do not exercise FIFO/special-file substitution or the Lstat-to-open race.
- [x] Confirm the generic `readRecoveryEpochFile` implementation uses `os.Lstat`, then blocking `os.Open`, then descriptor `Stat`/`SameFile`, and only afterward performs a 9-byte bounded read. Therefore the size bound does not mitigate a FIFO blocking during `Open`.
- [x] Distinguish the platform paths: Linux and Windows route through their own descriptor-relative implementations; the `!linux && !windows` path delegates to the generic pathname reader. The concern is specifically the portable fallback and any other caller of the generic helper, not the Linux/Windows specialized reader.
- [ ] Add a fallback-target FIFO test that runs the reader in a subprocess with a hard timeout (avoid leaking a permanently blocked goroutine); include replacement-race coverage if a deterministic injection seam can be introduced without weakening production behavior.
- [ ] Decide per supported fallback OS whether a native nonblocking/no-follow implementation can be provided; otherwise document the residual race as a platform limitation rather than asserting that `Lstat`/`SameFile` closes it.
- Validation status: source inspection only; no Go 1.26 runtime tests or cross-builds executed in this environment. CI/Actions remain excluded.

---

## 2026-12-28 — Review portable WAL snapshot-open race coverage

- [x] Inspect the portable WAL fallback in `host_argument_transaction_registry_wal_fs_other.go`: `openHostArgumentTransactionWALSnapshotWithHook` performs `Lstat`, then blocking `os.Open`, then descriptor/path identity checks. As with the epoch fallback, the later `SameFile` checks cannot prevent a FIFO substituted between the first two operations from blocking in `Open`.
- [x] Inspect `host_argument_transaction_registry_wal_other_test.go`: deterministic regular-file replacement tests exist for WAL and snapshot opens, but no FIFO replacement test currently exercises the snapshot-open boundary.
- [x] Inspect `host_argument_transaction_registry_wal_unix_fallback_test.go`: it already covers FIFO replacement during snapshot-temp cleanup using `O_NONBLOCK`; that is a separate path and does not cover portable snapshot opening.
- [ ] Add a subprocess-bounded FIFO replacement regression for `openHostArgumentTransactionWALSnapshotWithHook` on a target using `host_argument_transaction_registry_wal_fs_other.go`; preserve the existing deterministic regular-file replacement test.
- [ ] Evaluate whether each remaining fallback target can use a platform-specific nonblocking/no-follow open primitive. Do not change the shared fallback to a platform-specific syscall without build-tag isolation and native target validation.
- Validation status: source/test inspection only; no Go 1.26 test or cross-build executed. CI/Actions remain excluded.

---

## 2026-12-28 — Refine fallback FIFO scope and existing test patterns

- [x] Recheck build constraints before generalizing the WAL snapshot finding: `host_argument_transaction_registry_wal_fs_other.go` is selected only when the target is not Linux, Windows, Darwin, FreeBSD, OpenBSD, NetBSD, DragonFly, AIX, or Solaris. Darwin/BSD/AIX/Solaris have dedicated descriptor-relative snapshot readers; the pathname fallback finding must not be attributed to those targets.
- [x] Confirm the recovery epoch reader fallback is broader (`!linux && !windows`) and therefore remains a separate, wider portability concern than the WAL snapshot fallback.
- [x] Inspect the existing Unix receipt-journal FIFO regression in `host_argument_transaction_mutation_receipt_read_other_unix_test.go`: it uses a bounded wait and opens a FIFO writer after timeout to release a potentially blocked reader before failing. This is a useful cleanup pattern, but it is not a subprocess hard-timeout test and does not exercise WAL/epoch snapshot paths.
- [x] Resolve the WAL `fs_other` target set using `go tool dist list` plus Go build-tag aliases: after Android→Linux, iOS→Darwin, and illumos→Solaris matching, the remaining targets are `js`, `plan9`, and `wasip1`. These do not provide a POSIX named-pipe test target; do not add an inapplicable FIFO regression to this fallback. Preserve deterministic regular-file replacement coverage instead.
- [ ] For the broader epoch fallback, split Unix-like targets from non-Unix targets if introducing `O_NONBLOCK|O_NOFOLLOW` via `x/sys/unix`; preserve a portable implementation for targets without those flags and state its limits.
- Validation status: build-tag and source inspection only; no Go 1.26 native test or cross-build executed. CI/Actions remain excluded.

---

## 2026-12-28 — Correct WAL fallback FIFO target assumptions

- [x] Use Bash `go tool dist list` and `go help buildconstraint` to resolve implicit GOOS aliases: Android also matches Linux, iOS also matches Darwin, and illumos also matches Solaris.
- [x] Derive the actual `host_argument_transaction_registry_wal_fs_other.go` target set from its build constraint: among the listed GOOS values, only `js`, `plan9`, and `wasip1` remain. The earlier suggestion to target illumos for this fallback was incorrect because illumos selects the Solaris implementation.
- [x] Correct the active queue: do not add a POSIX FIFO regression to the WAL `fs_other` target set. Keep its deterministic regular-file replacement coverage; prioritize FIFO tests for the broader epoch fallback only on Unix-like targets that can create named pipes.
- [ ] Split the epoch fallback by supported OS capability and add a FIFO-safe reader implementation for applicable Unix targets; retain an explicit conservative fallback for targets without the required open flags/APIs.
- Validation boundary: only Go toolchain metadata/build-tag resolution was run under local Go 1.23.2. No repository checkout, project test, cross-build, or production edit. Go 1.26 environment gate remains open; CI/Actions excluded.

---

## 2026-12-28 — Identify an existing Unix FIFO regression failure in receipt reading

- [x] Re-read `host_argument_transaction_mutation_receipt_read_other.go`: its `!linux` implementation performs `Lstat` followed by blocking `os.Open`, then validates descriptor identity. A FIFO substituted before/during the open can block before the later checks.
- [x] Re-read `host_argument_transaction_mutation_receipt_read_other_unix_test.go`: `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking` runs that reader against a FIFO and waits two seconds. On timeout it opens a writer to release the blocked reader, then calls `t.Fatal`. Thus the test is a failure detector, not evidence that the current reader passes; source inspection predicts a failure on FIFO-capable targets selecting the `!linux` reader.
- [x] Confirm the existing Unix test's target set (`aix || darwin || dragonfly || freebsd || netbsd || openbsd || solaris`) and that the repository already depends on `golang.org/x/sys/unix`. Existing Darwin/BSD/AIX/Solaris WAL implementations demonstrate descriptor-relative `openat` and nonblocking/no-follow flags on several of those targets, but do not by themselves prove every Unix target's exact API availability.
- [x] Reconfirm the Recovery Epoch fallback has the same Lstat-to-blocking-Open weakness, with broader `!linux && !windows` selection; its generic helper additionally caps the read at nine bytes only after open succeeds.
- [ ] Fix the Unix receipt reader with a platform-scoped nonblocking/no-follow open, validate regular-file type before reading, and retain the existing frame-size validation. Keep a separate conservative reader for targets without those primitives.
- [ ] Apply the same capability split to Recovery Epoch reader; use directory-relative open where supported and preserve the nine-byte bound.
- [ ] Run `TestPortableReceiptJournalReaderRejectsFIFOWithoutBlocking`, receipt corruption/frame-boundary tests, and epoch symlink/FIFO/high-water tests natively on Go 1.26 for each affected target. Do not mark these tests passing from static inspection.
- Finding classification: deterministic source-level defect in the current Unix receipt reader/test contract; runtime test has not been executed in this environment. No production code changed in this review because no Go 1.26 checkout/native Unix runner is available. CI/Actions excluded.

---

## Latest source-review notes (2026-12-28)


### 2026-12-28 — Recheck Windows root-relative recovery-gate open and timeout coverage

- [x] Re-read `openWindowsRecoveryGateAtRoot`: it pins the verified root directory handle, uses relative `NtCreateFile` with `FILE_OPEN_REPARSE_POINT` and no delete sharing, then verifies the returned handle is a regular non-reparse disk file. Existing-entry handling is an exclusive `FILE_CREATE` followed by `FILE_OPEN` on the name-collision path; it does not block on the package-local semaphore while the OS lock is held.
- [x] Re-read `acquireHostArgumentTransactionMutationBatchRecoveryGateWithOpener`: local semaphore wait is context-selectable; the native open itself is synchronous and has no cancellation primitive in this wrapper; after open, cancellation is checked before attempting the nonblocking OS lock and again after lock/identity validation.
- [x] Confirm existing coverage includes root replacement rejection, regular gate creation, root-relative competing-process serialization, and injected opener/validation cancellation cleanup. The injected opener test does not establish cancellation of a blocked native `NtCreateFile` call.
- [x] Review conclusion: no deterministic source-level deadlock was established. The reported stack's `0s` elapsed time remains consistent with the suite-wide timeout firing as this test began. Do not add an async goroutine wrapper around the native open: without a cancellable kernel operation that could leak a blocked goroutine and file/root handles.
- [ ] Obtain isolated Go 1.26.5 Windows results for `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` and `TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary`; if the former still hangs, capture its own timeout stack and elapsed time before changing native gate behavior.
- Validation: GitHub source review only. No local checkout, Windows runtime, Go 1.26.5 execution, or cross-build was available in this session. CI/Actions remain excluded.


### 2026-12-28 — Verify ambiguous recovery-lease publication failure contract

- [x] Re-read `TestRecoveryLeaseAcquireUsesInjectedDirectorySyncBoundary` and the `Acquire` publication sequence. The existing contract intentionally returns no lease when the post-publication directory sync fails, while retaining the visible marker: the sync result is ambiguous, so the store must fail closed rather than silently roll back ownership state.
- [x] Confirm the regression test requires explicit, externally verified stale-owner cleanup before that marker can be reclaimed. This is deliberate crash-safety behavior, not an orphan that may be automatically deleted or a safe case for Acquire to return a lease alongside an error.
- [x] Confirm the epoch sync-failure regression separately consumes the uncertain epoch and ensures the next acquisition advances to the next value instead of reusing it.
- [ ] Keep native Go 1.26.5 execution of the lease publication, epoch high-water, and Windows takeover regressions as an open validation gate; source inspection does not establish runtime success.
- Validation: existing test and production source reviewed on GitHub; no code changed and no test executed in this session. CI/Actions remain excluded.


### 2026-12-28 — Bind lease release authorization to an intact stale-cleanup audit

- [x] Re-read the release path: when the active marker is absent, a lease object may complete release only after finding a verified stale-cleanup audit bound to the exact original marker digest and operation identity.
- [x] Add `TestRecoveryLeaseReleaseRejectsTamperedStaleCleanupAudit`: acquire a lease, perform explicitly verified stale cleanup, alter the persisted audit's marker digest, and assert that the old lease's `Release` fails with the stale-epoch error instead of accepting the altered evidence.
- [ ] Run this regression together with `TestVerifiedStaleLeaseCleanupWaitsForInFlightReceiptPublication`, `TestMutationBatchRecoveryLeaseReleaseRejectsUnexpectedMissingMarker`, and the two Windows takeover/fencing regressions on Go 1.26.5.
- Validation: test added by source update only; it has not been executed in this environment. No claim of test success. CI/Actions remain excluded.


### 2026-12-28 — Reject ambiguous stale-cleanup audit JSON

- [x] Re-read the cleanup-audit reader and compare its decoder with the lease-marker decoder. The marker decoder rejects duplicate keys, unknown fields, and trailing JSON, but cleanup audits used permissive `json.Unmarshal`, which silently accepts duplicate keys and unknown fields.
- [x] Add a dedicated strict cleanup-audit decoder. It rejects duplicate keys (including case-insensitive aliases accepted by encoding/json), non-object roots, trailing JSON, and unknown fields before returning audit evidence.
- [x] Route stale-cleanup audit verification through the strict decoder; malformed evidence now fails closed rather than being interpreted using encoding/json's last-key-wins behavior.
- [x] Add focused regressions for valid audit JSON, duplicate keys, case-insensitive duplicate aliases, unknown fields, and trailing JSON in the existing consolidated `host_argument_test.go`.
- [ ] Execute the focused decoder and stale-cleanup release regressions under Go 1.26.5, followed by the relevant lease tests and full package suite. This environment has no repository checkout and cannot run the required native Windows validation.
- Validation: source and test changes committed directly to `main`; no local Bash test was run. CI/Actions remain excluded.


### 2026-12-28 — Record Windows Recovery Lease Release timeout after publisher-error regression

- [x] Record the user-reported `go test ./... -json -timeout=300s` result: exit 1 after the five-minute package timeout, with `TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError` as the only reported active test.
- [x] Trace the supplied stack to `lease.Release()` -> `removeRecoveryEntryAtRoot` -> deferred `dir.Close()` -> Windows `CloseHandle` at `host_argument_transaction_recovery_lease_marker_root_windows.go:77`. The publisher callback and its injected error assertions occur before the deferred Release, so the evidence localizes the stall to cleanup after publication-error propagation, not to the publisher callback.
- [x] Inspect the Windows removal implementation: it opens a read-only child handle, verifies exact bytes and identity, reopens the same entry with DELETE access, marks that handle for deletion, closes the child handle, then returns through the directory-handle close defer. The stack alone does not establish whether the kernel close is blocked by pending deletion, a filesystem/filter driver, or another Windows handle interaction.
- [ ] Re-run `go test . -run '^TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError$' -count=1 -v -timeout=45s` on Go 1.26.5 Windows with an outer command timeout above 60 seconds, preserving the complete stack if it reproduces.
- [ ] Run the successful Windows root-relative marker removal regression `TestRecoveryLeaseMarkerRootReadAndRemove` independently. Do not use `TestRecoveryLeaseMarkerRootRemovalRejectsReplacedContents` as the unlink-path probe: it rejects changed bytes before reaching the delete operation and therefore cannot exercise the hanging successful-removal path. Then run the Release regression independently to distinguish low-level removal from lease lifecycle.
- [ ] Add narrowly scoped phase diagnostics or an injectable close boundary only after the isolated run confirms the exact blocking phase; do not weaken pinned-root deletion, skip closing handles, or change publisher error propagation as a speculative workaround.
- Validation: user-reported full-suite run failed by timeout; no local checkout or Windows runtime is available in the assistant execution container. No test pass is inferred. CI/Actions remain excluded.


### 2026-12-28 — Correct the Windows marker-removal isolation probe

- [x] Inspect the existing positive-path regression `TestRecoveryLeaseMarkerRootReadAndRemove`: it writes a marker, reads it, calls `removeRecoveryEntryAtRoot` with matching bytes, and verifies the entry is absent. This is the correct isolated probe for the successful unlink path.
- [x] Correct the prior diagnostic recommendation: `TestRecoveryLeaseMarkerRootRemovalRejectsReplacedContents` intentionally supplies mismatching expected bytes and returns before opening the DELETE handle or calling `NtSetInformationFile`; it cannot reproduce a hang at the directory-handle close after successful deletion.
- [ ] Run `go test . -run '^TestRecoveryLeaseMarkerRootReadAndRemove$' -count=1 -v -timeout=45s` on Go 1.26.5 Windows. If it times out at the same directory CloseHandle, the problem is in the low-level successful removal path and not specific to Lease.Release.
- [ ] If the positive low-level removal test passes, run `go test . -run '^TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError$' -count=1 -v -timeout=45s` and compare the Release path. Keep the outer shell/reply timeout above 60 seconds so the Go timeout stack is preserved.
- Validation: source/test inspection only; no local checkout or Windows runtime is available here. No tests executed. CI/Actions remain excluded.


### 2026-12-28 — Confirm the Go 1.26.5 Windows close boundary

- [x] Inspect the Go 1.26.5 Windows runtime source used by the reported toolchain. `internal/poll.(*FD).Close` decrements the descriptor reference and waits for destruction; `FD.destroy` unregisters the poller and calls `syscall.CloseHandle` for ordinary file handles. This is consistent with the supplied stack and confirms the observed block is inside the native handle-close call, not in the lease mutex, marker read, or Go file I/O path.
- [x] Re-check `removeRecoveryEntryAtRoot`: the read handle is explicitly closed before the delete-capable handle is opened; the delete-capable child handle is explicitly closed after the synchronous `NtSetInformationFile(FileDispositionInformation)` call; only then does the deferred parent directory handle close run. The source uses a synchronous child handle and validates the NTSTATUS/IO_STATUS_BLOCK, but source inspection cannot establish why the filesystem blocks while closing the parent handle.
- [ ] Use the positive-path test `TestRecoveryLeaseMarkerRootReadAndRemove` as the first Windows isolation run, then compare with `TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError`. If the positive-path test reproduces, add phase-level test instrumentation around directory open, child open/read/close, disposition call, delete-handle close, and parent close before changing production behavior.
- Validation: Go 1.26.5 runtime source and repository source inspected remotely; no project tests executed because this environment has no checkout or Windows runtime. No production change is justified yet. CI/Actions remain excluded.


### 2026-12-28 — Review Go os.File wrapping of native Windows directory handles

- [x] Trace the directory-handle construction in `openHostArgumentTransactionStoreDirectoryPlatform`: `CreateFile` returns a synchronous directory handle, `os.NewFile` wraps it, metadata and reparse-point checks run, and callers later pass `dir.Fd()` as `OBJECT_ATTRIBUTES.RootDirectory` to synchronous `NtCreateFile` calls.
- [x] Compare with Go 1.26.5 Windows `os.File.Fd` and `internal/poll.FD.Close/destroy`: `Fd` disassociates the handle from IOCP before exposing it; Close waits for FD destruction, which ultimately invokes `CloseHandle`. No project-owned asynchronous operation or outstanding read on the parent directory handle is apparent in the inspected removal path.
- [x] This reduces (but does not eliminate) the likelihood that an outstanding Go file-I/O operation is keeping the parent directory descriptor alive. It does not explain a native `CloseHandle` stall, and it is not sufficient evidence to change the handle wrapper or bypass `os.File.Close`.
- [ ] On the affected Windows host, run `TestRecoveryLeaseMarkerRootReadAndRemove` first. If it reproduces, instrument only the test path with phase logs immediately before/after directory open, child read close, DELETE-handle open, `NtSetInformationFile`, DELETE-handle close, and parent close. Capture whether the native call returns and whether the child entry is absent before the parent close.
- Validation: remote source review only; no Go tests executed. No production changes. CI/Actions excluded.


### 2026-12-28 — Corrected Windows os.File runtime interpretation

- [x] Inspect Go 1.26.5 `internal/syscall/windows.IsNonblock`: it queries `FileModeInformation` with `NtQueryInformationFile` and classifies handles carrying synchronous-I/O mode bits as blocking.
- [x] The project's directory `CreateFile` flags do not include `FILE_FLAG_OVERLAPPED`, and the native child opens explicitly request `FILE_SYNCHRONOUS_IO_NONALERT`. Therefore `os.NewFile` wraps these as blocking handles; subsequent `dir.Fd()` does not disassociate an IOCP association because the descriptor is not pollable/overlapped. Correct the earlier shorthand that implied this path necessarily disassociates IOCP.
- [x] Go's `os.NewFile` does perform the `IsNonblock` query during wrapping, but that occurs immediately after handle creation, before this path issues child operations. The supplied hang stack is later in `CloseHandle`; there is no evidence that the initial mode query is the reported blocking point.
- [ ] Keep the next experiment unchanged: run the positive-path `TestRecoveryLeaseMarkerRootReadAndRemove` on the affected Windows host; if it reproduces, collect phase logs around the native operations before making a production change.
- Validation: Go 1.26.5 source inspection and repository source inspection only; no project tests executed. No production changes. CI/Actions excluded.


### 2026-12-28 — Cross-path check of Windows pinned-directory close

- [x] Confirm the pinned root is opened by `CreateFile` with read-attributes, synchronize, list-directory, and add-file access, shared read/write/delete, and backup-semantics plus open-reparse-point flags. It is then checked for directory type, captured identity, and non-reparse status.
- [x] Compare the marker removal path with independent Windows code paths: `cleanupRecoveryTempsAtRootWithEnumerationHook`, `cleanupHostArgumentTransactionStoreOrphanTemps`, marker reads, marker publication, and directory sync all open the same pinned-root abstraction and close the resulting `os.File` handle. The temp cleanup and staging cleanup paths also perform child unlink operations before closing the root handle.
- [x] This indicates the observed parent-directory `CloseHandle` stall may be a shared pinned-directory-handle lifecycle issue rather than unique to marker removal. It is not proof: these paths may differ in filesystem state, access pattern, or whether the directory contains pending-delete entries.
- [x] The shared close path means a useful discriminating experiment should compare: (1) open/validate/close an otherwise idle pinned directory; (2) open/read/close a child then close the directory; (3) open DELETE child, mark delete, close child, then close directory. Keep each case in an isolated temporary directory and log before/after each close. This can be implemented as Windows-only tests using the existing helpers, without weakening production behavior.
- [ ] Do not change production handle flags or replace `os.File.Close` until the above cases run on the affected Windows filesystem. In particular, do not remove the parent close or ignore close errors.
- Validation: source inspection only; no Go tests executed. CI/Actions excluded.


### 2026-12-28 — Add isolated Windows pinned-directory close probes

- [x] Added Windows-only `TestWindowsPinnedDirectoryCloseStages` in the existing Windows platform test file, with three independent subtests: idle directory open/close; child open/read/close followed by parent close; and DELETE child open/disposition/close followed by parent close.
- [x] Each operation emits a `t.Log` stage marker. Run with `-v` and a bounded Go timeout to identify the last completed native-handle boundary if the affected host stalls.
- [x] The delete case verifies the child pathname is absent after the DELETE handle closes and before the parent directory close, separating namespace completion from the final parent-handle close.
- [ ] Execute on the affected Windows host before changing production handle behavior. Suggested command: `go test . -run '^TestWindowsPinnedDirectoryCloseStages$' -count=1 -v -timeout=60s`; keep the outer command timeout above 75 seconds so the Go timeout stack is retained.
- Validation: source edit only; no Windows runtime available in this environment. No Go tests claimed. CI/Actions excluded.


### 2026-12-28 — Avoid redundant Windows receipt-directory handle close after no-op sync

- [x] Triage the new Windows timeout in `TestMutationBatchReconcilesInOrderAndPersistsEachReceipt`: the stack reaches `FileHostArgumentTransactionMutationReceiptStore.Save -> syncRoot -> syncHostArgumentTransactionStoreDirectory -> dir.Close -> CloseHandle`.
- [x] Confirm Windows reports receipt directory-entry sync as unsupported and `syncWALSnapshotDirectory` is a no-op on `!unix`. The previous receipt `syncRoot` path nevertheless opened a verified directory handle solely to run that no-op and immediately close the handle.
- [x] Change the default receipt `syncRoot` path to skip this redundant open/close when `DirectorySyncSupported()` is false. The Save call sites reach this boundary only after journal reading/validation or publication through the verified pinned-directory path. Explicit injected `syncDirectory` callbacks retain their existing root-validation and error-propagation behavior; platforms with real directory sync retain the platform implementation.
- [x] Existing tests already cover observable injected sync failures, retry after ambiguous publication, directory-sync capability reporting, removed roots, and replacement directories. These paths were reviewed as regression coverage; they were not executed in this environment.
- [ ] Run the focused Windows regression first: `go test . -run '^(TestMutationBatchReconcilesInOrderAndPersistsEachReceipt|TestFileMutationReceiptStoreDirectorySyncCapabilityMatchesPlatformImplementation|TestFileMutationReceiptStoreReportsRemovedDirectory|TestFileMutationReceiptStoreRejectsBackingPathReplacedByFile|TestFileMutationReceiptStoreRejectsBackingDirectoryReplacedByDirectory)$' -count=1 -v -timeout=90s`. Then run the previously added `TestWindowsPinnedDirectoryCloseStages` separately to continue diagnosing the broader CloseHandle issue.
- Validation: remote source change and test-coverage review only. No Go tests executed; Windows runtime is unavailable in this environment. CI/Actions excluded.


### 2026-12-28 — Isolate Windows recovery-epoch child-handle close

- [x] Triage `TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion`: the new stack no longer points at receipt-directory sync. It stops in `readRecoveryEpochFileAtRecoveryRoot` at the deferred `file.Close()`, after the epoch file has been opened relative to the pinned recovery root, metadata-validated, and read.
- [x] Confirm the Windows epoch reader closes the child epoch file before the deferred parent directory handle. The reported stack identifies the child file's `CloseHandle`, not the receipt store's directory-sync path. The earlier receipt sync optimization therefore does not address this independent close boundary.
- [x] Extend `TestWindowsPinnedDirectoryCloseStages` with `read-recovery-epoch-through-pinned-root`, which writes a valid eight-byte epoch counter and invokes the exact production Windows reader. This complements the generic child-read/parent-close probe and isolates the epoch reader's complete open/validate/read/child-close/parent-close sequence.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root$' -count=1 -v -timeout=60s` on the affected Windows host. Compare with the existing `read-child-then-close-directory` subtest and capture the final stage.
- [ ] If the epoch-reader probe hangs, collect a second stack and filesystem/antivirus context before changing handle access flags or replacing `os.File.Close`. Do not skip closing the epoch handle: that would leak handles and weaken lifecycle guarantees.
- Validation: remote source inspection and Windows-only test addition; no Go tests executed here. CI/Actions excluded.


## 2026-12-28 — Record atomic host-boundary fencing regression pass

- [x] Record the user-reported Bash result under Go 1.26.5 Windows: `go test . -run '^TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary$' -count=1 -v -timeout=60s` passed with exit 0.
- [x] User-reported independent predecessor-lease test passed (exit 0): `go test . -run '^TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover$' -count=1 -v -timeout=60s`.

## 2026-12-28 — Record combined stale-owner fencing regressions pass

- [x] User-reported Go 1.26.5 Windows Bash result: `go test . -run '^(TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary|TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover)$' -count=1 -v -timeout=120s` passed (exit 0).
- [x] Both stale-owner regressions pass together in one package process, covering atomic Host-boundary fencing and predecessor lease rejection after takeover.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root$' -count=1 -v -timeout=60s` on the affected Windows host; capture the final `stage:` log.
- [ ] Re-run the full suite only after confirming local branch/worktree state and arranging an outer Bash timeout longer than the Go test timeout.
- Validation: user-reported local Bash test passed (exit 0); no test was run in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Propagate Windows Recovery Epoch close errors

- [x] Review the Windows Recovery Epoch reader against adjacent pinned-root readers and find that its two deferred `Close()` calls silently discarded errors.
- [x] Change the reader to use named return values and join child-file and parent-directory close failures into the returned error, preserving the child-before-parent close order and existing bounded read/identity checks.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root$' -count=1 -v -timeout=60s` on Go 1.26.5 Windows. This diagnostic is still needed to determine whether native `CloseHandle` blocks; propagating returned close errors does not fix or explain a blocking close.
- [ ] Run the focused Recovery Epoch reader, recovery lease reopen/retry, and Windows package regressions after the close-stage probe.
- Validation: source change committed; no Bash tests executed in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Propagate Unix epoch and receipt journal close errors

- [x] Review portable Unix Recovery Epoch and Receipt Journal readers after the Windows close-error hardening; both silently discarded file close failures, and the epoch reader also discarded pinned-root directory close failures.
- [x] Update the Unix Recovery Epoch reader to join file and directory close failures into its named return error while preserving descriptor-relative `openat`, `O_NOFOLLOW`, `O_NONBLOCK`, regular-file validation, and the nine-byte read bound.
- [x] Update the portable Unix Receipt Journal reader to join file close failures into its named return error while preserving `O_NOFOLLOW`, `O_NONBLOCK`, regular-file validation, and frame validation.
- [ ] Run Unix reader tests and cross-builds for AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris with Go 1.26.5; no runtime or cross-build validation was available in the assistant environment.
- [ ] Run the Windows pinned-root close probe to determine whether the reported native `CloseHandle` block reproduces after the close-error propagation change.
- Validation: source changes committed; no Bash tests executed in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Complete close-error propagation across pinned Unix readers

- [x] Continue the Unix descriptor-reader audit: the transaction-store reader silently discarded both child-file and pinned-directory close failures; the Recovery Lease Marker root reader discarded its pinned-directory close failure; the descriptor-relative marker publisher discarded its pinned-directory close failure.
- [x] Join those close failures into named return errors with `errors.Join`, preserving existing read, validation, publication, and sync errors. The transaction-store reader retains child-before-parent close order.
- [ ] Run the portable Unix reader and recovery-marker regression suites and the seven-target Go 1.26.5 cross-build matrix; execution remains pending in the user's environment.
- Validation: source changes committed directly to `main`; no Bash tests or cross-builds executed in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Extend close-error handling to Linux readers and Unix marker removal

- [x] Audit Linux-specific Receipt Journal and Recovery Epoch readers; both still discarded child-file close errors despite the portable Unix equivalents being hardened.
- [x] Join Linux child-file close failures into returned errors while preserving `O_NOFOLLOW`, `O_NONBLOCK`, regular-file checks, frame validation, and the nine-byte epoch read bound.
- [x] Audit descriptor-relative Unix Recovery Lease Marker removal; it reported child descriptor errors but discarded the pinned root directory close failure. Join that failure into the removal result without changing unlink ordering or identity checks.
- [ ] Run Linux and portable Unix reader/marker regression tests under Go 1.26.5, then execute the AIX, Darwin, DragonFly, FreeBSD, NetBSD, OpenBSD, and Solaris cross-build matrix.
- [ ] Run the Windows pinned-root Recovery Epoch close probe; this remains independent and unverified.
- Validation: three source changes committed directly to `main`; no local Bash tests or cross-builds executed in the assistant environment. CI/Actions excluded.


## 2026-12-28 — Finish Linux Recovery Lease Marker reader/publisher close handling

- [x] Audit Linux-specific marker operations after the cross-platform reader changes. The pathname marker reader discarded its file close error; the pinned-root marker reader discarded both child-file and directory close errors; the publisher discarded directory close errors and deferred temp-file close failures on early exits.
- [x] Join close failures into named return errors for both Linux marker readers and the publisher. Track whether the temp file has already been explicitly closed so the deferred cleanup does not treat a second `Close` as a new failure; preserve the original explicit close error when it occurs.
- [x] Also harden the standalone Linux recovery-epoch counter reader to propagate its file close error.
- [ ] Run Linux marker/epoch/receipt regression tests and the full package suite under Go 1.26.5; no test execution occurred in the assistant environment.
- [ ] Run the Windows pinned-root epoch close probe and the seven supported Unix cross-builds; both remain pending.
- Validation: four Linux production files updated and verified on remote `main`; CI/Actions excluded.


## 2026-12-28 — Reassess Recovery Epoch close stall and Linux marker publisher cleanup

- [x] Reconfirm the active remote development ref is `main` at `23ac86a93715a984e2c3c1d2a646a1e82bc727db`; no other branch was selected or modified.
- [x] Inspect the Windows pinned-root Recovery Epoch reader after the reported full-suite timeout. Its child-file and parent-directory `Close()` failures are now joined into the returned error, but the calls remain synchronous; error propagation cannot resolve a `CloseHandle` that itself blocks. Keep the isolated `TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root` probe as a required diagnostic, and do not claim the timeout is fixed without its Windows Bash result.
- [x] Reinspect the Linux root-relative Recovery Lease Marker publisher: the temp file is synced and explicitly closed before no-replace `linkat`; deferred cleanup closes the temp file on early exits and joins close errors, then closes the pinned directory. Existing publication ordering and owner-preservation behavior remain unchanged.
- [x] Confirm the marker publisher's existing regression coverage remains consolidated in `host_argument_test.go`; no per-case test file was added.
- [ ] Obtain the isolated Windows Recovery Epoch close-stage result, then rerun the named reopen/retry regression and full Go 1.26.5 suite with an outer Bash timeout longer than the Go test timeout. The stale-owner pair passing does not cover this close-stage failure.
- [ ] Run the Linux/portable Unix reader and marker regressions plus the seven-target Unix cross-build matrix; source inspection is not a substitute for execution.
- Validation: remote source review only. No Bash test, cross-build, or local worktree inspection was available in this assistant environment; no test is marked passed from this review. CI/Actions remain intentionally excluded.


## 2026-12-28 — Reconcile reported receipt retry test with remote main

- [x] Recheck the latest remote `main` ref (`3210aa32a09572e945b0ad39fdb40dc41e3f126c`) before further edits; repository default branch and active branch remain `main`.
- [x] Inspect the complete remote `host_argument_test.go` and receipt-store implementation around directory-sync retry. Remote main contains `TestFileMutationReceiptStoreReopenResyncsPublishedReceiptAfterDirectorySyncFailure` and the idempotent `Save` path calls `syncRoot()` when the already-published receipt exactly matches.
- [x] The user-reported test name `TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion` is not present in the current remote main test source. Do not infer that the local failure has been fixed or that the test is obsolete: the earlier timed-out pull left the user's actual local branch/worktree status unverified, and the reported test may exist in local-only changes or a different checkout state.
- [ ] Before changing the receipt retry implementation or synchronizing code, obtain the user's current Bash `git status --short --branch`, `git rev-parse HEAD`, and the exact test source/result. Preserve any local modifications; do not reset, clean, or overwrite them.
- [ ] Once local/remote provenance is reconciled, inspect whether the reported recovery-lease-fenced retry path uses the same receipt store instance, a reopened store, or a different wrapper; verify the journal remains contiguous and exactly one version is published after sync retry.
- Validation: remote source inspection only. No Bash test was executed and no runtime result is inferred. CI/Actions remain excluded.


## 2026-12-28 — Correct receipt retry test inventory and narrow Windows close diagnosis

- [x] Correct the previous iteration's test-inventory statement: the current remote `main` does contain `TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion` in `host_argument_test.go` (around line 17603). The earlier claim that this test was absent was an inspection error; do not use that claim to explain the user's timeout.
- [x] Re-read the complete regression. It publishes Applying, injects a post-publication directory-sync failure for Applied, verifies the frame through a newly opened store, retries through the reopened store under the same live lease, and asserts the journal versions are exactly `[1 2]` plus a final successful reopen/load.
- [x] Re-read the Windows epoch reader and the Windows pinned-directory stage probe. The reader opens the pinned root, opens the child relative to it, reads at most nine bytes, then closes the child and parent via deferred `os.File.Close`; close errors are joined, but a synchronous close that does not return remains outside error handling.
- [x] The existing Windows probe separates idle directory close, child-read then child/parent close, production epoch-reader close path, and child-delete then parent close. Its logs can identify the last completed stage when run with `-v`.
- [ ] Obtain the exact Windows Bash output for `go test . -run '^TestWindowsPinnedDirectoryCloseStages$' -count=1 -v -timeout=60s`. Do not alter handle flags, close order, or replace the pinned-root reader speculatively before this stage evidence is available.
- [ ] Then rerun `go test . -run '^TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion$' -count=1 -v -timeout=120s`, followed by the full package suite with an outer Bash timeout longer than the Go timeout.
- Validation: remote source inspection only; no Bash tests or cross-builds executed. CI/Actions remain excluded.


## 2026-12-28 — Add stage-level callbacks to the Windows Recovery Epoch close probe

- [x] Keep the public/internal production entry point `readRecoveryEpochFileAtRecoveryRoot` behavior unchanged: it delegates to a private helper with both close callbacks bound to `os.File.Close`.
- [x] Extract the existing reader body into `readRecoveryEpochFileAtRecoveryRootWithClose`. It rejects missing close callbacks, preserves pinned-directory and relative-child opens, preserves the 9-byte read limit, joins close errors, and retains LIFO close order (child file first, parent directory second).
- [x] Upgrade the Windows `read-recovery-epoch-through-pinned-root` probe to log immediately before and after each real production close callback. The final log now distinguishes a child-handle close stall from a parent-directory close stall.
- [ ] Run `go test . -run '^TestWindowsPinnedDirectoryCloseStages$' -count=1 -v -timeout=60s` on the affected Windows Git Bash host and capture the last stage log.
- [ ] Run the focused receipt retry regression and then the full Go test suite after the Windows probe result is known.
- Validation: inspected the exact GitHub commit diffs and verified only the intended reader and Windows test files changed in these two code commits. No local Bash execution or Windows runtime validation is available in this session; do not mark the new probe as passed. CI/Actions remain excluded.


## 2026-12-28 — Verify Windows Recovery Epoch close-error aggregation

- [x] Add `TestWindowsRecoveryEpochReaderCloseErrors` alongside the existing Windows platform tests. It exercises the extracted reader with real file/directory handles and injected close errors, asserts both errors remain discoverable through `errors.Is`, and verifies strict child-before-parent close order.
- [x] Verify that the helper rejects a missing close callback before opening handles.
- [x] Correct import ordering and keep the stage-probe documentation attached to `TestWindowsPinnedDirectoryCloseStages` rather than the new test.
- [ ] Run `go test . -run '^(TestWindowsRecoveryEpochReaderCloseErrors|TestWindowsPinnedDirectoryCloseStages)$' -count=1 -v -timeout=90s` on Windows Git Bash. Then rerun the focused receipt retry regression and full package suite.
- Validation: reviewed the GitHub diffs for the test addition and tidy-up; no local Bash, gofmt, Windows runtime, or cross-build execution was available. Do not treat source inspection as a passing test. CI/Actions remain excluded.


## 2026-12-28 — Complete symmetric close-callback validation and retry local checkout

- [x] Extend `TestWindowsRecoveryEpochReaderCloseErrors` to reject both missing close callbacks (file and directory), covering the symmetric guard paths.
- [x] Verify the new test-only commit changes only `host_argument_platform_windows_test.go`.
- [ ] Execute the Windows close-stage and close-error tests on the affected Windows Git Bash host; the result is still required before changing native handle flags or close behavior.
- [ ] Rerun the focused receipt retry test and full Go suite after Windows diagnosis.
- Validation attempt: the available Linux shell reports Go 1.23.2, but an isolated shallow clone failed because this execution environment cannot resolve `github.com`. No local repository checkout was created, no Go tests were run, and no local user worktree was touched. GitHub remote inspection confirms `main` at `dacbdafabdae93e6d570294111e59e574377218c`. CI/Actions remain excluded.


## 2026-12-28 — Cover Windows Recovery Epoch child-open failure cleanup

- [x] Extend `TestWindowsRecoveryEpochReaderCloseErrors` with a missing-child case. The Windows NTSTATUS translation maps object-name/path-not-found to `os.ErrNotExist`, so the test asserts the original open failure and injected parent-directory close failure are both preserved via `errors.Is`.
- [x] Assert the file close callback is not invoked when the child handle was never opened, while the parent directory close callback still runs exactly once.
- [x] Review `windowsTransactionStoreNTStatusError` and the relative `NtCreateFile` error path to ground the not-exist assertion in the implementation.
- [ ] Run `go test . -run '^TestWindowsRecoveryEpochReaderCloseErrors$' -count=1 -v -timeout=60s` on Windows, then the pinned-directory stage probe, receipt retry regression, and full suite.
- Validation: remote diff/source inspection only. No local test or gofmt execution is available in this session; this test remains unverified until run on Windows. CI/Actions remain excluded.

## 2026-12-28 — Resume iteration and reconcile remote main with available Bash environment

- [x] Recheck the remote branch search for the repository: the matching development branch is `main`; no branch was created, switched, or modified during this inspection.
- [x] Recheck recent commits. Remote `main` is at `30113a453c6169d5fc0954dd79fb3bf8e72bcbcd` (`docs: record Windows epoch open cleanup coverage`), following the Windows Recovery Epoch child-open cleanup regression commit `edc98e634790604f9a9af9b45d6c86c1dbaef166`.
- [x] Re-read the active task ledger and the latest implementation notes. P001 remains the highest-priority active task; P002/P003/P004 remain implemented but not runtime-accepted.
- [x] Reinspect the Unix Recovery Epoch reader and its consolidated test file. Confirmed pinned-root identity validation, descriptor-relative `Openat`, `O_NOFOLLOW|O_NONBLOCK`, regular-file validation, a nine-byte read cap, and FIFO/symlink/boundary regression cases. This is source review, not execution evidence.
- [x] Reinspect the Unix Recovery Lease Marker removal path. Confirmed descriptor-relative opens and `Unlinkat`, plus the documented final same-name replacement window between identity recheck and unlink.
- [x] Reinspect the Windows Recovery Epoch reader and its close-error helper. Confirmed child-before-parent close order, joined close errors, callback validation, and the missing-child cleanup regression in the latest commit.
- [ ] Obtain the user's actual local `git status --short --branch` and `git rev-parse HEAD` after the earlier timed-out pull. The available execution container is at `/`, has no checkout of this repository, and therefore cannot establish the user's local worktree state.
- [ ] Run project tests and cross-builds under Go 1.26. The available Bash environment reports `go1.23.2 linux/amd64`, while `go.mod` requires Go 1.26; do not run or report project tests as valid under this incompatible toolchain.
- [ ] Continue P001 by reconciling the user's Go 1.26.5 Windows Git Bash checkout and collecting the exact targeted test output for the Windows close-stage probe, close-error regression, receipt retry regression, and full suite. Then continue the independent Unix runtime/cross-build acceptance for P002/P003/P004.
- Validation: Bash environment inspection confirmed no repository checkout and Go 1.23.2. Remote GitHub source/commit inspection only; no project test, gofmt, or cross-build was executed. No production source change is claimed. CI/Actions were not inspected.


## 2026-12-28 — Reject non-regular Unix recovery markers before reading

- [x] Reinspect the Unix direct marker reader, pinned-root marker reader, and pinned-root removal path after reviewing their special-file protections.
- [x] Found a validation-order defect: each path opened with `O_NONBLOCK` but performed a bounded read before checking the opened descriptor's file type. Although this prevents the usual FIFO open hang, it can still issue a read against a non-regular device before rejecting it.
- [x] Reorder all three paths to stat and validate the opened descriptor as a regular file (and, where applicable, the expected inode) before reading any bytes.
- [x] Preserve explicit file-close error propagation on every early return, including descriptor-stat failure and non-regular/replaced entries; use `errors.Join` so a nil close error is not formatted as a spurious wrapped error.
- [x] Reuse the existing Unix marker tests for regular files, symlinks, FIFOs, size bounds, and removal identity checks; no test file was added.
- [ ] Run the direct marker reader, root-relative marker reader, removal, and publication regressions on Go 1.26.5 for the affected Unix targets; then run the Unix cross-build matrix and the Windows suite.
- Validation: source-only change review. No local checkout is available and the current Bash environment has Go 1.23.2, so no project tests, gofmt, or cross-build were executed. Do not mark P004 complete until runtime acceptance succeeds. CI/Actions were not inspected.


## 2026-12-28 — Reject Linux recovery FIFO before quarantine read

- [x] Reinspect the Linux-specific `removeRecoveryEntryAtRoot` implementation, distinct from the portable Unix implementation updated in the previous iteration.
- [x] Found the same validation-order issue in the Linux quarantine path: it called `io.ReadAll` immediately after `file.Stat`, and only afterward checked `Mode().IsRegular()`. The descriptor was opened with `O_NONBLOCK`, so FIFO open was nonblocking, but a read was still attempted before rejecting the special file.
- [x] Move the regular-file check directly after descriptor stat and before any content read. Reject non-regular entries without reading, while closing both the child file and pinned directory and preserving both close errors with `errors.Join`.
- [x] Keep the existing Linux stale-marker FIFO regression in `host_argument_platform_linux_test.go`; it already verifies that stale cleanup rejects and preserves a FIFO entry. No new test file was created.
- [ ] Run the Linux stale-marker FIFO, same-content replacement/quarantine, and marker reader regressions on Go 1.26.5, then the full suite and Unix cross-build matrix.
- Validation: source review and GitHub commit only. No local repository checkout is available in this Bash environment; Go 1.23.2 does not satisfy the repository's Go 1.26 requirement. No tests, gofmt, or cross-builds were executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve close failures in the portable receipt journal reader

- [x] Reinspect Linux, Unix, and fallback receipt journal readers alongside their existing tests.
- [x] Confirm Linux and supported Unix readers already use named return errors and join deferred file-close failures into the returned error.
- [x] Found that the portable fallback reader (build constraint !linux && !aix && !darwin && !dragonfly && !freebsd && !netbsd && !openbsd && !solaris) used a bare defer file.Close(), silently discarding close failures on successful reads and on earlier error returns.
- [x] Change the fallback reader to named return values and join a contextual close error using errors.Join, preserving the primary read/stat/identity error while making close failures observable.
- [x] Keep the existing portable regular-file and directory-rejection tests in the current test file; no test-file fragmentation.
- [ ] Run portable reader tests on Go 1.26.5 for Windows and at least one other fallback target, then run the receipt journal regression group and full suite.
- Validation: source inspection and remote commit only. No local project checkout is available in this Bash environment; installed Go is 1.23.2 while the module requires Go 1.26. No tests, gofmt, or cross-builds were executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve portable recovery epoch reader close failures

- [x] Extend the cross-platform close-error audit from receipt journals to the shared recovery epoch counter reader.
- [x] Found the non-Linux recovery epoch reader used a bare defer file.Close(), discarding close failures after a successful read and when an earlier validation/read error was returned.
- [x] Use named return values and errors.Join with a contextual close error, preserving the primary operation error.
- [x] Keep existing recovery epoch reader tests and platform-specific tests; no test-file fragmentation.
- [ ] Run recovery epoch reader regressions on Go 1.26.5 across Linux, Windows, and a supported Unix target; run relevant receipt/recovery tests and full suite.
- Validation: source inspection and remote commit only. No local project checkout is available in this Bash environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. No tests, gofmt, or cross-builds were executed. CI/Actions were not inspected.


## 2026-12-28 — Validate fallback recovery epoch entry names

- [x] Compare recovery epoch entry-name validation across Linux, Windows, supported Unix, and portable fallback readers.
- [x] Found the fallback reader joined the caller-supplied name to the root without applying the shared single-entry-name validator used by the other platform implementations. A traversal or absolute path could therefore escape the intended recovery root.
- [x] Apply validateHostArgumentTransactionStoreEntryName before root validation and pathname construction.
- [x] Add fallback-build-tagged regression coverage for empty, dot, dot-dot, parent traversal, absolute path, and valid regular-file reads.
- [ ] Run the fallback reader tests on Go 1.26.5 for an applicable fallback target, plus Linux/Windows/Unix recovery epoch suites and full tests.
- Validation: source inspection and remote commits only. No local project checkout is available in this Bash environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. Tests, gofmt, and cross-builds were not executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve fallback transaction-store reader close failures

- [x] Audit the compatibility transaction-store reader after the receipt journal and recovery epoch close-error fixes.
- [x] Found both the opened entry handle and pinned directory handle were closed with bare deferred Close calls, discarding close failures on success and on early error returns.
- [x] Convert the limited reader to named returns and join contextual file-close and directory-close errors; defer order preserves entry-before-directory close.
- [x] Add fallback-build-tagged tests for regular-file reads, invalid/escaping names, and directory rejection.
- [ ] Run fallback reader tests on a supported fallback target with Go 1.26.5; run reader regressions for Linux, Windows, Unix, and full suite.
- Validation: remote source review and commits only. No local checkout is available in this environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. No tests, gofmt, or cross-builds were executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve portable transaction-store directory close failures

- [x] Audit non-Linux/non-Windows transaction-store directory lifecycle across open, enumeration, portable publication, and directory-sync preparation.
- [x] Found identity-check error paths and the enumeration/publication/sync helpers discarded directory-handle Close failures.
- [x] Join close errors with the primary identity/stat/read errors; make publication and sync preparation abort if the validated directory handle cannot be closed cleanly.
- [x] Keep the documented pathname check-to-use limitation unchanged; this change improves error observability and does not claim to remove portable races.
- [ ] Run applicable Unix and fallback-target directory/store tests on Go 1.26.5, followed by the full suite.
- Validation: remote source review and commit only. No local project checkout is available in this environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. Tests, gofmt, and cross-builds were not executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve fallback recovery epoch temp cleanup failures

- [x] Audit portable Recovery Epoch publication and failure cleanup.
- [x] Found the fallback cleanup closure discarded temporary-file Close and Remove errors on chmod/write/sync failures; rename failure also discarded removal errors.
- [x] Track close/publication state and join contextual close/removal failures into the named return error without double-closing an already-closed handle.
- [x] Preserve the published epoch when directory sync fails, report the sync failure explicitly, and avoid treating a post-rename file as an unpublished temp.
- [x] Add fallback-build-tagged regression coverage injecting directory-sync failure and checking the published epoch bytes and absence of leftover temp files.
- [ ] Run applicable Unix and fallback-target Recovery Epoch writer/reader suites on Go 1.26.5, then the full suite.
- Validation: remote source review and commits only. No local project checkout is available in this environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. Tests, gofmt, and cross-builds were not executed. CI/Actions were not inspected.


## 2026-12-28 — Preserve recovery gate acquisition close failures

- [x] Verify the Recovery Epoch increment call site: `Acquire` holds the per-operation cross-process recovery gate from before the current-owner check through epoch allocation and marker publication, so concurrent acquisitions for the same operation are serialized; the writer is not independently callable as a lease-store transaction.
- [x] Audit recovery-gate acquisition failure paths and found opened gate handles were closed with ignored errors after context cancellation, lock failure, and identity validation failure.
- [x] Join contextual gate-file close failures with the primary acquisition error on every post-open failure path, including cancellation while waiting for the OS lock.
- [x] Re-fetch and inspect the modified acquisition function; no ignored `_ = file.Close()` remains in that function.
- [ ] Run recovery lease/gate regression tests and the full suite on Go 1.26.5. Fault-injected close-error coverage remains desirable if a deterministic close seam can be added without broadening production API surface.
- Validation: remote source review and commits only. No local project checkout is available in this environment; installed Go 1.23.2 is below the module's Go 1.26 requirement. Tests, gofmt, and cross-builds were not executed. CI/Actions were not inspected.

## 2026-12-28 — Verify real Receipt Store lease takeover fencing

- [x] Inspect the existing `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` coverage in `host_argument_test.go`: it exercises a real file-backed recovery lease store and receipt store, not only an in-memory guard.
- [x] Record user-reported Go 1.26.5 Windows result: `go test . -run '^TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover$' -count=1 -v -timeout=60s` passed (exit 0).
- [x] Confirm the test asserts epoch-1 predecessor Save rejection after epoch-2 takeover; epoch-2 successor handoff and terminal receipt persistence across store reopen; predecessor Release rejection with the precise stale-epoch error; byte-for-byte preservation of the successor's durable marker; and successful active validation of the successor lease.
- [ ] Continue the broader P001/P002/P003/P004 acceptance gates: inspect the user's local branch/worktree; run the complete Go 1.26.5 suite; execute applicable Unix runtime regressions and the supported Unix cross-build matrix. This isolated Windows regression does not satisfy those gates.
- Validation: user-reported targeted Windows test only; no local test command was run in the assistant environment. CI/Actions were not inspected.

## 2026-12-28 — Extend Unix recovery marker removal race coverage

- [x] Record the user-reported Go 1.26.5 Windows atomic-host-boundary regression result: `go test . -run '^TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary$' -count=1 -v -timeout=60s` passed (exit 0). This is a repeat targeted confirmation, not a full-suite result.
- [x] Review the Unix descriptor-relative marker removal path: it pins the root directory, uses `openat(O_NOFOLLOW|O_NONBLOCK)`, validates the opened entry identity and bytes, then performs a second identity check before `unlinkat`.
- [x] Add Unix build-tagged regression tests that replace a regular marker with a symlink or FIFO after the initial `Lstat`; assert removal rejects both substitutions, preserves the symlink target/FIFO entry, and does not block on FIFO open.
- [ ] Run the two new Unix marker-removal race tests on a supported Unix Go 1.26.5 runtime, then run the complete marker removal/read/publish suites and supported Unix cross-build matrix.
- [ ] Keep the residual final identity-check-to-`unlinkat` pathname race explicitly open: POSIX `unlinkat` cannot conditionally unlink only a previously verified inode. Do not claim the second check makes this last interval atomic; assess a platform-specific safe strategy separately before changing production semantics.
- Validation: new test source was committed after remote source review, but was not executed in this environment. The reported Windows atomic-host-boundary test is user-provided and does not execute these Unix-only tests. No local checkout/Go 1.26.5 toolchain is available here. CI/Actions were not inspected.

## 2026-12-28 — Validate stale recovery lease audit schema

- [x] Record user-reported Go 1.26.5 targeted result: `go test . -run '^TestStaleRecoveryLeaseAuditDecoderRejectsAmbiguousJSON$' -count=1 -v -timeout=60s` passed (exit 0).
- [x] Review the strict decoder: it already rejects duplicate/case-insensitive duplicate keys, unknown fields, and trailing JSON, but previously accepted unsupported schema versions and structurally valid records with missing identity, digest, verification, or timestamp values.
- [x] Harden decoding to require schema version 1, nonblank domain/operation/fingerprint/verification, an exact canonical lowercase 32-byte SHA-256 digest, and a canonical UTC RFC3339Nano timestamp. Keep duplicate-key and unknown-field rejection unchanged.
- [x] Extend the existing decoder regression test with unsupported version, missing/blank verification, malformed and uppercase digest, invalid timestamp, and noncanonical UTC-offset timestamp cases. The valid fixture now uses a real 64-character lowercase digest.
- [ ] Run the expanded decoder test and stale-cleanup/release integration regressions on Go 1.26.5, then the complete suite. The user-reported pass predates these new semantic assertions and does not validate this latest edit.
- Validation: source and test changes reviewed through the GitHub repository API and committed to `main`; no local Go test was executed in this environment. CI/Actions were not inspected.

## 2026-12-28 — Extend stale recovery audit semantic boundary tests

- [x] Record user-reported Go 1.26.5 integration results: `TestRecoveryLeaseReleaseRejectsTamperedStaleCleanupAudit`, `TestVerifiedStaleLeaseCleanupWaitsForInFlightReceiptPublication`, and `TestMutationBatchRecoveryLeaseReleaseRejectsUnexpectedMissingMarker` all passed (exit 0). These are targeted integration regressions, not a full-suite result.
- [x] Tighten audit timestamp validation to reject the zero `time.Time` value in addition to malformed and noncanonical UTC RFC3339Nano encodings.
- [x] Extend the existing decoder test with missing domain, operation ID, fingerprint, and zero-timestamp cases. Preserve the existing valid audit fixture and malformed-input cases.
- [ ] Run the expanded decoder test together with the three stale-cleanup/Release integration regressions on Go 1.26.5; the reported integration pass occurred before this latest zero-timestamp change and does not verify the newly added cases.
- [ ] Continue P001/P002/P003/P004 platform and full-suite acceptance gates; no Unix runtime or cross-build acceptance is implied by these Windows-targeted test results.
- Validation: production and test changes were reviewed remotely and committed to `main`; no local tests were executed in this environment. CI/Actions were not inspected.

## 2026-12-28 — Preserve combined receipt publication failures

- [x] Record user-reported Go 1.26.5 result: `TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError` passed (exit 0). This is a targeted test, not full-suite acceptance.
- [x] Extend the existing publisher-error regression to inject a publisher failure and a recovery-gate close failure in the same call; assert `errors.Is` can identify both causes and that the publisher ran exactly once for that invocation.
- [x] Reset the injected gate closer before deferred lease release so the test isolates the combined-error contract without contaminating cleanup.
- [ ] Run `TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError` and `TestRecoveryLeaseGateCloseErrorsPropagateFromValidationAndReceiptPublication` on Go 1.26.5. The reported pass predates this combined-failure assertion.
- Validation: test source reviewed and committed to `main`; no local Go test was executed in this environment. CI/Actions were not inspected.

## 2026-12-28 — Verify recovery marker removal content binding

- [x] Record user-reported Go 1.26.5 result: `TestRecoveryLeaseMarkerRootRemovalRejectsReplacedContents` passed (exit 0). The regression confirms removal refuses a pathname whose current bytes differ from the caller's expected marker bytes and preserves the replacement contents.
- [x] Review the platform implementations: Unix descriptor-relative removal and the portable pathname fallback both compare the opened regular file's bytes with `expectedData` and recheck file identity before unlink/removal.
- [ ] Retain the documented residual check-to-unlink race: portable fallback has a pathname check-to-`os.Remove` window; Unix `unlinkat` is relative to the pinned directory but cannot atomically condition unlink on the previously verified inode. Do not claim either path eliminates hostile concurrent replacement.
- [ ] Run the combined receipt publisher/gate-close error regression added in the preceding iteration; the most recent user result covers marker removal, not that receipt test.
- Validation: implementation and test source reviewed remotely; the marker-removal test pass is user-reported. No local tests were executed in this environment. CI/Actions were not inspected.

## 2026-12-28 — Exercise FIFO rejection through the pinned-root marker reader

- [x] Record user-reported Go 1.26.5 result: `TestRecoveryLeaseMarkerRootReadAndRemove` passed (exit 0), covering the root-relative marker read/remove happy path.
- [x] Extend the Linux-specific marker reader tests with `TestRecoveryLeaseMarkerRootReadRejectsFIFOWithoutBlocking`. Exercise `readRecoveryLeaseMarkerAtRoot` itself (not only the standalone pathname reader), assert prompt rejection, and verify the FIFO remains untouched.
- [ ] Run the new root-reader FIFO test together with `TestRecoveryLeaseMarkerRootReadAndRemove`, `TestRecoveryLeaseMarkerRootRejectsSymlinkAndReplacement`, and the standalone FIFO reader regression on Go 1.26.5.
- [ ] Continue platform-specific review: Linux uses descriptor-relative `openat`; BSD/macOS-family Unix and Windows have separate root-relative implementations. This Linux test does not establish runtime acceptance on those targets.
- Validation: test change committed to `main` and source/imports reviewed remotely; no local Go tests were executed in this environment. CI/Actions were not inspected.

## 2026-12-28 — Reject receipt-store root symlink substitution

- [x] Record user-reported Go 1.26.5 results: ordered mutation-batch reconciliation and per-receipt persistence; directory-sync capability/platform agreement; removed-root reporting; backing-path replacement by a regular file; and backing-directory replacement by another directory all passed (exit 0).
- [x] Change receipt-store `validateRoot` from `os.Stat` to `os.Lstat`. The store canonicalizes its root when opened, so a later symlink/reparse-point substitution must be rejected even when following that link would reach the original directory inode.
- [x] Add `TestFileMutationReceiptStoreRejectsBackingPathReplacedBySymlink`: rename the original root, substitute a directory symlink at the original pathname, require both Load and Save to report `ErrHostArgumentTransactionStoreRootReplaced`, and verify the original directory remains untouched. The test skips where directory symlink creation is unavailable.
- [ ] Run the five user-reported receipt-store tests plus `TestFileMutationReceiptStoreRejectsBackingPathReplacedBySymlink` on Go 1.26.5; the five reported passes predate this change and do not validate the new regression.
- Validation: production and test changes committed to `main` and remotely re-fetched for source verification; no local Go tests were executed in this environment. CI/Actions were not inspected.

## 2026-12-28 — Verify Windows pinned-directory close stages and root reparse rejection

- [x] Record user-reported Go 1.26.5 Windows result: `TestWindowsPinnedDirectoryCloseStages` passed (exit 0), covering idle parent-handle close, child-read then parent close, recovery-epoch reader child/parent close, and DELETE-child then parent close.
- [x] Review the Windows directory-handle path: `openHostArgumentTransactionStoreDirectoryPlatform` opens with `FILE_FLAG_OPEN_REPARSE_POINT` semantics, validates directory identity (including creation time), and rejects reparse-point roots using handle metadata.
- [x] Add `TestWindowsPinnedDirectoryRejectsRootReparsePoint` to the existing Windows platform test file. It creates a directory symlink at the root pathname, requires the pinned-directory opener to reject it, and verifies the target sentinel remains unchanged. The test skips when Windows symlink privileges/Developer Mode are unavailable.
- [ ] Run `TestWindowsPinnedDirectoryRejectsRootReparsePoint` on Go 1.26.5 Windows; the reported close-stage pass predates this new regression and does not validate it.
- [ ] Run the receipt-store root symlink substitution regression on Windows as well; it exercises the generic `Lstat` validation path.
- Validation: Windows production code and test source reviewed remotely; new test committed to `main`. No local Windows test was executed in this environment. CI/Actions were not inspected.


## 2026-12-28 — Verify the Windows pinned-root Recovery Epoch reader close stage

- [x] Record the user-reported Go 1.26.5 Windows result for `TestWindowsPinnedDirectoryCloseStages/read-recovery-epoch-through-pinned-root`: passed (exit 0).
- [x] This verifies the Recovery Epoch reader's child-file close and pinned parent-directory close stage in the Windows close-error regression group.
- [ ] Continue the remaining Windows root-reparse and receipt-store root-symlink regressions; this targeted pass does not validate those separate protections or the complete Windows suite.
- [ ] Continue P001/P002/P003/P004 platform acceptance gates, including Linux/Unix runtime coverage and supported Unix cross-builds.
- Validation: user-reported targeted Windows subtest only; no local test was executed in the assistant environment. CI/Actions were not inspected.
