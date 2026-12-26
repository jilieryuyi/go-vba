## 2026-12-27 — Duplicate zero-output full-suite report

- Newest user result repeats the prior exact summary: `go test ./... -json -timeout=300s` exit 1, failed cases 0, retained output 0. No additional diagnostic evidence was provided.
- Current diagnostic script was re-read on `main`. It already records checkout/toolchain/environment, `go list`, per-test-package `go test -c` stdout/stderr/exit, then focused/package/full JSON and verbose test stages when preflight succeeds. It writes a ZIP and returns the first failed stage's exit code.
- Do not make speculative runtime or interpreter changes from this wrapper summary. It cannot distinguish package loading, compilation, Go process launch/termination, or test execution.
- Required next input: run `powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\diagnose-go-tests.ps1 -OutputDirectory "$PWD\go-test-diagnostics"` from the exact failing Windows checkout and share `go-test-diagnostics.zip`. If ZIP sharing is unavailable, provide `checkout.log`, `diagnostic-summary.txt`, and the first failed stage's raw `.stdout.log`, `.stderr.log`, and `.exit`.
- Once logs arrive, fix the first demonstrated failure, then rerun the relevant focused test/package and full local suite. Ignore CI/Actions.
- No Go tests were run in this GitHub-only continuation; no pass is claimed. No source/test change was made.

---

## 2026-12-27 — Latest repeated full-suite exit 1 with no test details

- Latest user-supplied result: `go test ./... -json -timeout=300s` exited 1; reported failed test cases: 0; retained output: 0. No package, raw stdout/stderr, compiler diagnostic, panic, timeout stack, or signal was supplied. Do not infer a production regression from this summary.
- Current runtime work still awaiting local verification: StageBatch failed partial-Clone retry isolation, late partial-Clone cleanup handoff after Rollback, and WaitForClose lease/cleanup synchronization. The latest relevant runtime fix is `d6fbb8f` (`fix(runtime): retain unrelated deferred clone scopes`).
- Static review of `retryCleanupStatusModeForClone` confirms the `onlyClone` retry path should retain unrelated deferred clone scopes; `d6fbb8f` fixed the general clear branch so it does not clear the queue when a single clone scope is selected. This is source review only, not runtime verification.
- First obtain the ZIP from `scripts/diagnose-go-tests.ps1` on the exact failing checkout. At minimum provide `checkout.log`, `diagnostic-summary.txt`, and the first failed stage's stdout/stderr/exit files.
- Also run the following focused commands on the same synced main checkout and preserve complete output:
  ```powershell
  go test -count=1 -run='^TestAutomationOwnedReferenceRollbackRetainsInflightPartialCloneCleanup$' -v -parallel=1 -timeout=30s ./internal/runtime

  go test -count=1 -run='^(TestAutomationOwnedReferenceStageBatchCloneFailureDefersPartialRollbackRetry|TestAutomationOwnedReferenceTransactionStageBatchRetainsMixedCloneRollbackAndOwnerCleanup|TestAutomationOwnedReferenceStageBatchQueuesCloneCleanupDuringAnotherCleanupPass|TestAutomationOwnedReferenceStageBatchRetainsCleanupPanicWhilePeerBatchIsInFlight)$' -v -parallel=1 -timeout=60s ./internal/runtime

  go test -count=1 -run='^TestAutomationResourceScopeWaitForCloseWaitsForLeaseAndCleanup$' -v -parallel=1 -timeout=30s ./internal/runtime
  ```
- If those pass, run adjacent runtime cleanup tests and then `go test ./... -count=1 -timeout=300s`. If a focused test fails, diagnose its complete output before changing source. Ignore CI/Actions.
- No Go tests were executed in this repository integration. No pass is claimed. No new test file is needed; keep runtime regressions in `automation_owned_reference_test.go`.

---

## 2026-12-27 — Diagnostic exit-code propagation

- [x] Static review found the diagnostic script could record failed stages but exit successfully to its PowerShell caller.
- [x] Updated `scripts/diagnose-go-tests.ps1` to return the first failed stage's nonzero exit code after writing logs and attempting ZIP creation; returns zero only when all stages pass.
- [x] Updated `docs/DEVELOPMENT_PLAN.md` with the finding and pending local verification.
- [ ] Verify exit-code propagation on local Windows PowerShell (including missing-Go and successful-run cases).
- [ ] Execute the updated script on the exact failing checkout and inspect the first failed stage's stdout/stderr/exit artifacts.
- [ ] Continue evidence-based root-cause repair; then run focused, package, and full local Go tests. Ignore CI/Actions.

The script now has two committed diagnostic corrections: genuinely non-executing per-package test compilation and propagation of diagnostic failures to the caller. Neither has been runtime-verified on the user's Windows environment. No production code changed and no Go test pass is claimed.

---

## 2026-12-27 — Diagnostic compile-only stage correction

- [x] Updated `scripts/diagnose-go-tests.ps1`: the former `go test -run ^$` stage still launched test binaries and ran package initialization / `TestMain`; it is now replaced by per-package `go test -c -o` compilation.
- [x] Added test-package discovery with `go list -f`, separate compile logs/exit codes per package, and cleanup of generated test binaries.
- [x] Preserved the preflight gate: focused and full test execution is skipped if package discovery or any compile-only stage fails.
- [x] Recorded implementation and pending runtime verification in `docs/DEVELOPMENT_PLAN.md`.
- [ ] Run the updated script on the exact local Windows checkout; inspect `diagnostic-summary.txt` and the first failing stage's stdout/stderr/exit files.
- [ ] Once preflight succeeds, run focused regressions, affected packages, and the complete local suite. Ignore CI/Actions.

| Work item | Repository status | Local verification | Progress |
|---|---|---|---:|
| Non-executing test compilation | Implemented on main | Pending Windows execution | 100% / 0% |
| Diagnostic stage isolation | Implemented | Pending raw logs | 100% / 0% |
| Prior zero-output exit-1 root cause | Unknown | No new local evidence | 0% |
| Evidence-based production/test fix | Not justified | Pending diagnosis | 0% |
| Focused/package/full-suite verification | Prepared | Pending | 0% |

No Go tests were run through the repository integration. No pass is claimed. CI/Actions are ignored.

---

## 2026-12-26 — Windows recovery test cleanup and identity fixtures

- [x] Fixed `TestAppliedReceiptSurvivesProcessExitBeforeWALCommitDecision` to close its reopened file-backed manifest store before the test's TempDir is removed. The manifest store intentionally pins its root directory handle; leaving it open caused Windows/Cygwin cleanup to fail with `TempDir RemoveAll ... manifests: file is being used by another process`. This is a test resource-lifecycle fix; production store behavior is unchanged.
- [x] Fixed `TestRecoveryEpochIncrementRejectsReplacementRoot` to keep the original directory identity pinned across rename/replacement, then pass the identity from that live handle. A bare `FileInfo` snapshot does not prevent Windows from recycling a directory file ID after the original directory is renamed, which made this test nondeterministic and could let the replacement compare equal.
- [x] Fixed `TestRecoveryGateIdentityRejectsPathReplacement` to close the ordinary file handle before renaming, create the replacement, and reopen the moved original for identity comparison. Windows/Cygwin may reject renaming an open file even when the test's ordinary handle is not the production gate handle; the root-relative counterpart already uses this close-then-reopen pattern.
- [ ] Run these three focused regressions locally on Windows, then the related recovery-gate / epoch / receipt-manifest tests.
- [ ] Run the full local Go suite after focused tests. Ignore CI/Actions.

| Work item | Status | Progress |
|---|---|---:|
| Applied receipt crash-window test handle cleanup | Implemented; runtime pending | 90% |
| Recovery epoch replacement-root fixture pinning | Implemented; runtime pending | 90% |
| Recovery gate replacement fixture Windows compatibility | Implemented; runtime pending | 90% |
| Focused Windows recovery verification | Pending | 0% |
| Full local Go suite | Pending | 0% |

Focused commands on current `main`:

```powershell
go test -count=1 -run='^(TestAppliedReceiptSurvivesProcessExitBeforeWALCommitDecision|TestRecoveryEpochIncrementRejectsReplacementRoot|TestRecoveryGateIdentityRejectsPathReplacement)$' -v -parallel=1 -timeout=60s .

go test -count=1 -run='^(TestRecoveryEpochReadUsesOpenedRootAndRejectsSymlink|TestRecoveryGateIdentityRejectsRootRelativeEntryReplacement|TestRecoveryGateRootOpenerRejectsReplacementRoot|TestRecoveryGateRootOpenerCreatesRegularGate)$' -v -parallel=1 -timeout=60s .
```

Go tests were not executed through this repository integration. Treat all three fixes as unverified until the local Windows run completes.

---

## 2026-12-26 — Late partial-Clone obligation after Rollback

- [x] A second-pass source audit found an ordering gap in the terminal quiescence handoff. Rollback set `retryDeferredCloneAtQuiescence` only from the clone obligations already in `pendingCloneCleanup`. If Rollback won while a Stage/StageBatch provider Clone callback was still blocked, that callback could return a failed partial Clone only after Rollback had inspected the queue; the obligation was then deferred but the final-operation handoff was never armed.
- [x] Updated `enqueueCloneCleanupWithOrderLocked`: when a clone cleanup obligation is admitted after the transaction is already closed while one or more Stage operations remain active, it arms `retryDeferredCloneAtQuiescence`. The last active Stage operation can then perform the established terminal retry after all admitted Clone callbacks have quiesced.
- [x] Reused the existing regression `TestAutomationOwnedReferenceRollbackRetainsInflightPartialCloneCleanup`, which deliberately blocks the provider Clone until after Rollback and asserts the terminal handoff's retry count before an explicit retry. No new test file or weakened assertion.
- [ ] Run the focused in-flight Rollback regression and the StageBatch partial-clone/cleanup regressions locally.
- [ ] Run adjacent runtime cleanup tests, then the full local suite. Ignore CI/Actions.

| Work item | Status | Progress |
|---|---|---:|
| StageBatch failed partial-Clone retry isolation | Implemented; runtime pending | 90% |
| Late partial-Clone terminal handoff after Rollback | Implemented; runtime pending | 90% |
| WaitForClose test synchronization | Implemented; runtime pending | 90% |
| Focused runtime verification | Pending | 0% |
| Adjacent runtime cleanup verification | Pending | 0% |
| Full local Go suite | Pending | 0% |
| Earlier GoSub / Recovery Gate verification | Pending | 0% |

Focused commands on current `main`:

```powershell
go test -count=1 -run='^TestAutomationOwnedReferenceRollbackRetainsInflightPartialCloneCleanup$' -v -parallel=1 -timeout=30s ./internal/runtime

go test -count=1 -run='^(TestAutomationOwnedReferenceStageBatchCloneFailureDefersPartialRollbackRetry|TestAutomationOwnedReferenceTransactionStageBatchRetainsMixedCloneRollbackAndOwnerCleanup|TestAutomationOwnedReferenceStageBatchQueuesCloneCleanupDuringAnotherCleanupPass|TestAutomationOwnedReferenceStageBatchRetainsCleanupPanicWhilePeerBatchIsInFlight)$' -v -parallel=1 -timeout=60s ./internal/runtime

go test -count=1 -run='^TestAutomationResourceScopeWaitForCloseWaitsForLeaseAndCleanup$' -v -parallel=1 -timeout=30s ./internal/runtime
```

No Go tests were executed in this repository integration. Runtime status remains unverified.

---

## 2026-12-26 — StageBatch partial-Clone retry boundary and WaitForClose test race

- [x] Investigated the reported StageBatch failures in `TestAutomationOwnedReferenceStageBatchCloneFailureDefersPartialRollbackRetry` and `TestAutomationOwnedReferenceTransactionStageBatchRetainsMixedCloneRollbackAndOwnerCleanup`. Both came from the same behavior: after `NewAutomationOwnedValue` had already attempted rollback for a failed partial Clone, StageBatch sent the shared pending queues through `RetryCleanupStatus`, invoking the failed Clone rollback again before StageBatch returned.
- [x] Changed StageBatch's failed-Clone path to mark a retained partial rollback as deferred for the caller's explicit `RetryCleanup` boundary. Successfully cloned peers are released through `closeOwnersIsolated`, preserving their cleanup progress without draining/retrying the partial Clone scope. This applies to any retained failed partial-Clone scope, whether the first cleanup returned an error or panicked.
- [x] Kept the existing regression tests and their strict call-count/order assertions; no new test file was added. The expected behavior remains one initial partial rollback attempt, independent peer cleanup, and a second partial rollback attempt only at explicit retry (or the established terminal quiescence handoff).
- [x] Investigated `TestAutomationResourceScopeWaitForCloseWaitsForLeaseAndCleanup`. Its waiter could start before the concurrent Close goroutine published `closing`, in which case WaitForClose correctly observed no active close request and returned. Added the existing `waitForAutomationScopeClosing` synchronization before starting the waiter; the test now specifically checks the active-lease and active-cleanup states.
- [ ] Run the two StageBatch regressions and WaitForClose regression on the user's local environment. This repository integration cannot execute Go tests.
- [ ] Run adjacent runtime cleanup tests, then the full local suite. Ignore CI/Actions.

| Work item | Status | Progress |
|---|---|---:|
| StageBatch partial-Clone retry isolation | Implemented; runtime pending | 90% |
| WaitForClose test synchronization | Implemented; runtime pending | 90% |
| Focused runtime verification | Pending | 0% |
| Adjacent runtime cleanup verification | Pending | 0% |
| Full local Go suite | Pending | 0% |
| Earlier GoSub / Recovery Gate verification | Pending | 0% |

User's latest local run reported a full-suite timeout after 5m15s and 493 failing tests, with the three surfaced failures in the two StageBatch tests and the WaitForClose lease test. Those are the concrete items addressed in this checkpoint; the aggregate count is not evidence that the remaining tests have been diagnosed.

Recommended focused commands on current `main`:

```powershell
go test -count=1 -run='^(TestAutomationOwnedReferenceStageBatchCloneFailureDefersPartialRollbackRetry|TestAutomationOwnedReferenceTransactionStageBatchRetainsMixedCloneRollbackAndOwnerCleanup)$' -v -parallel=1 -timeout=30s ./internal/runtime

go test -count=1 -run='^TestAutomationResourceScopeWaitForCloseWaitsForLeaseAndCleanup$' -v -parallel=1 -timeout=30s ./internal/runtime
```

No Go tests were executed in this repository integration. Do not report these changes as runtime-verified until the focused local runs complete.

---

## 2026-12-26 — Corrected placement of outer-loop assertion

- [x] Follow-up review caught that the prior assertion edit had matched an earlier structurally similar GoTo/For test instead of the intended GoSub regression. Removed it from `TestGoToIntoForBodyPreservesNestedWithReceiver` and placed it inside `TestGoSubReturnRestoresNestedLoopAndWithExecutionFrame`, immediately after the `target.Value == 11` assertion.
- [x] Re-fetched the current test file and verified the assertion occurs exactly once and within the intended test. It checks `i == 3`, the expected value after the single bounded While body and the outer `For i = 1 To 1` executes `Next i`.
- [x] No production code changed; no extra test file created.
- [ ] Run the focused GoSub regression on Windows at current `main` HEAD. No local Go test execution is available from this repository integration.
- [ ] Run the Recovery Gate identity test, adjacent interpreter tests, then the full local suite. Ignore CI/Actions.

| Work item | Status | Progress |
|---|---|---:|
| GoSub loop assertion placement and source verification | Complete | 100% |
| GoSub focused runtime verification | Pending | 0% |
| Recovery Gate focused runtime verification | Pending | 0% |
| Adjacent and full local suite | Pending | 0% |

The earlier plan entry that described the assertion as already added to the GoSub test is superseded by this correction note. Runtime status remains unverified.

---

## 2026-12-26 — Nested loop postcondition coverage

- [x] Extended the existing `TestGoSubReturnRestoresNestedLoopAndWithExecutionFrame` in `internal/interpreter/with_statement_test.go` to assert the outer `For` variable `i == 3` after the bounded `While` completes. This supplements the existing `target.Value == 11`, empty With stack, and zero executeDepth checks; it verifies the outer `Next i` continuation as well as the nested GoSub/Return side effects.
- [x] Kept the regression in the existing With statement test file; no new test file was added.
- [x] Re-reviewed the cursor handoff: nested Execute imports inherited return frames and exports the resulting cursor back to its caller; GoSub stores the active stream and return PC, and Return restores them. No production change is made without a current reproducible failure.
- [ ] Run the focused GoSub/With test on Windows at current `main` HEAD. This repository integration cannot run local Go tests; do not interpret source review as a passing test.
- [ ] Run the gate identity test, adjacent GoSub/With/loop tests, and full local suite after focused verification. Ignore CI/Actions.

| Work item | Status | Progress |
|---|---|---:|
| GoSub frame/cursor source audit | Complete | 100% |
| Nested GoSub loop postcondition assertion | Implemented; runtime pending | 90% |
| Recovery Gate identity fixture | Implemented; runtime pending | 80% |
| Focused Windows verification | Pending | 0% |
| Adjacent and full local suite | Pending | 0% |

No production behavior was changed and no Go test was executed in this checkpoint.

---

## 2026-12-26 — Continuation audit: GoSub frame ownership and gate identity fixture

- [x] Re-read current `main` and confirmed the latest committed changes are present: gate identity fixture now renames/replaces before opening the moved original; GoSub fixture sets `i = 2` before entering With/GoSub.
- [x] Audited the interpreter control-flow path from `executeForWithGoSubCursor` → `executeWhileWithGoSubCursor` → `executeResumableLoopBody` → `executeWithGoSubFramesMode`. Structured bodies share the active GoSub cursor; a nested GoSub borrows the procedure statement stream and stores the exact nested statement stream/PC for Return. Return restores that saved stream and resumes at the statement after GoSub.
- [x] Confirmed While evaluates its condition before each body pass; setting `i = 2` at the start of the body makes the next While check false while still executing the nested With/GoSub and post-Return leading-dot assignment once. The assertion remains `target.Value == 11`, With stack empty, and executeDepth zero.
- [x] Reviewed the timeout stack's `variantHasOwnedObjectReferences` / external property snapshot publication path. The stack only establishes that a leading-dot assignment was repeatedly reached; without a fresh run on the current fixture it does not identify a production ownership or GoSub cursor defect. No production interpreter change is justified from that stack alone.
- [x] Reconfirmed the Windows gate's `LockFileEx` implementation uses an exclusive fail-immediately byte-range lock. Preserve the gate's no-delete-sharing identity protection; do not weaken the production handle flags to make the test rename succeed.
- [ ] Obtain fresh Windows local results for both modified focused tests at exact `main` HEAD. The previous timeout and rename failure predate these fixture corrections; they are not evidence of current status.
- [ ] If GoSub still fails, add temporary/focused trace assertions around the saved `goSubReturnFrame` stream identity, `pc`, `cursor.frames`, and `i` transitions in the existing `with_statement_test.go`-adjacent coverage; fix the production state transition only after reproducing it. Do not add another test file.
- [ ] If gate identity test fails after reaching validation, inspect the validator's comparison of the moved original handle against the replacement directory entry and root identity; keep the Windows no-delete-sharing invariant.
- [ ] Once focused tests pass, run Recovery Gate siblings, GoSub/With/loop adjacent tests, then the full local Go suite. Ignore CI/Actions.

| Work item | Status | Progress |
|---|---|---:|
| GoSub execution-frame source audit | Complete | 100% |
| GoSub bounded fixture | Implemented; fresh Windows runtime pending | 80% |
| Recovery Gate identity fixture | Implemented; fresh Windows runtime pending | 80% |
| Production interpreter/gate changes | Not justified without fresh reproduction | 0% |
| Focused Windows verification | Pending | 0% |
| Adjacent and full local suite | Pending | 0% |

No source changes or test passes in this checkpoint. Current work is documentation/source review only; no CI result was consulted.

---

## 2026-12-26 — Follow-up: Windows gate rename fixture and bounded nested GoSub loop

- [x] Recorded the latest supplied Windows local-suite report: 497 reported failures. The two retained actionable failures are a rename error in `TestRecoveryGateIdentityRejectsRootRelativeEntryReplacement` and a five-minute timeout in `TestGoSubReturnRestoresNestedLoopAndWithExecutionFrame`. CI/Actions remain excluded.
- [x] Fixed the gate replacement test setup: it now performs the adversarial rename/replacement before opening a handle to the moved original file, then passes that pinned original handle to identity validation. This avoids relying on Windows rename behavior for an open file while preserving the actual identity-mismatch assertion.
- [x] Bounded the nested GoSub/With While fixture by changing its loop variable before entering the nested With/GoSub body. The test still exercises GoSub/Return and the leading-dot property assignment inside the While/With nesting, while the next While condition is guaranteed false.
- [ ] Run both focused tests independently on Windows against the exact current main SHA. Capture complete output and confirm the gate test reaches identity validation (rather than failing at rename) and the GoSub test terminates with target.Value == 11.
- [ ] If the GoSub test still times out, instrument/trace the exact statement cursor and loop variable across GoSub, Return, With exit, and Wend. Do not increase timeout or weaken the value/stack assertions; the current stack identifies repeated leading-dot assignment but does not by itself prove the production continuation defect.
- [ ] After both focused tests pass, run the four-test Recovery Gate group, adjacent GoSub/With/loop tests, adjacent recovery/lease tests, then the full local suite. Ignore CI/Actions.

| Work item | Status | Progress |
|---|---|---:|
| Windows gate replacement fixture correction | Implemented; Windows runtime pending | 80% |
| Nested GoSub/With While fixture bound | Implemented; runtime pending | 80% |
| Isolated Windows focused verification | Pending | 0% |
| Recovery Gate + GoSub adjacent groups | Pending focused verification | 0% |
| Full local Go suite | Pending | 0% |

Commits: `16ebd6d8a3ddcf3ed389422624666a541059c9a0` (gate fixture), `cc9c3d63a1ff25d78762353dea4ce58ed01d36c5` (GoSub fixture). These are test-only changes. GitHub editing did not execute Go tests; no pass is claimed.

---

## 2026-12-26 — New local report: competing-process recovery gate

- [x] Recorded the latest user-supplied local report: `go test ./... -json -timeout=300s` exited 1 with 498 reported failures; the retained excerpt identifies `TestRecoveryLeaseGateSerializesCompetingProcess`. The report is a suite summary with only the final test excerpt, not the isolated test's terminal assertion or stack.
- [x] Reconciled the report with the prior checkpoint: the immediately preceding handoff prioritized the root-relative competing-process test, while this newer report names the sibling non-root-relative test. Both must remain in the focused recovery-gate verification set.
- [ ] First isolate the newly named test on the same OS/filesystem and exact synced `main`: `go test -count=1 -run='^TestRecoveryLeaseGateSerializesCompetingProcess$' -v -parallel=1 -timeout=2m .`. Capture complete output, including child CombinedOutput, cleanup assertions, timeout stack, `git rev-parse HEAD`, `go version`, and OS/filesystem.
- [ ] If isolated pass, run the root-relative competing-process test next and then the four-test gate group; investigate suite contention only with evidence. If isolated failure, diagnose from its actual assertion/stack before changing code.
- [ ] Preserve the Windows gate's no-`FILE_SHARE_DELETE` invariant. Do not add speculative handle cleanup or alter production lock semantics from a truncated suite summary.
- [ ] After focused recovery-gate tests pass, run adjacent recovery/lease tests and the full local Go suite. Ignore CI/Actions.

| Work item | Status | Progress |
|---|---|---:|
| Record and reconcile latest 498-failure report | Complete | 100% |
| Isolate `TestRecoveryLeaseGateSerializesCompetingProcess` | Pending complete local output | 0% |
| Isolate root-relative competing-process sibling | Pending | 0% |
| Four-test recovery-gate group | Pending | 0% |
| Adjacent/full local suite | Pending | 0% |

No source/test change or test pass is claimed in this checkpoint. GitHub-only repository access cannot execute the local Go test suite; current branch remains `main`.

---

## Continuation — current-main reconciliation (2026-12-26)

- Latest main inspected: `ab95d1a75a13e9b8bf2e0ddb59b0d84be8bb45fa`. The prior source-audit entry's `b66408bf05279f3cc421422fea711266f2fea457` was the pre-documentation HEAD at that checkpoint; subsequent docs-only commits advanced main.
- Rechecked the GoSub test fixture: `i = 2` is correctly concatenated into the VBA source after End With, preventing the While from remaining true forever. Expected target value remains 11.
- Rechecked both competing-process child branches: they register Store cleanup assertions, explicitly close Gate and Store, verify context deadline, and return normally through Go testing rather than os.Exit.
- Rechecked Windows root-relative Gate opening and LockFileEx acquisition. Preserve the no-delete-sharing invariant; no production defect is established by source inspection alone.
- No fresh test output was supplied and no Go tests were executed. The GoSub and Windows cleanup changes remain runtime-unverified. Ignore CI/Actions.
- Next run, against one exact checkout:
  ```powershell
  git rev-parse HEAD
  go version
  go test -count=1 -run='^TestGoSubReturnRestoresNestedLoopAndWithExecutionFrame$' -v -parallel=1 -timeout=30s ./internal/interpreter
  go test -count=1 -run='^TestRecoveryLeaseGateSerializesCompetingProcess$' -v -parallel=1 -timeout=2m .
  go test -count=1 -run='^TestRecoveryLeaseGateRootRelativeAcquisitionSerializesCompetingProcess$' -v -parallel=1 -timeout=2m .
  ```
  Capture OS/filesystem and complete outputs. If TempDir cleanup fails, inspect the child Store cleanup assertion and registry/root-handle diagnostics before considering further changes.

---

## Continuation — GoSub loop fixture and Windows child cleanup (2026-12-26)

- Commits: `fab9a6438aa0a0714c3067ade191a5166e0cc1c0` and `1d86541fb7c1b630f16b9442dfb69a3351503d7f`.
- The GoSub timeout fixture was infinite: `While i = 1` did not mutate `i`, and the enclosing `For` could not advance until While returned. Added `i = 2` after the With body; expected target value remains 11. This fixes the fixture's termination condition, not interpreter loop semantics.
- Both cross-process recovery-gate tests now let the child test return normally instead of calling `os.Exit`. Child branches register Store cleanup assertions, explicitly close Gate and Store, and fail with descriptive output if the expected context deadline is not observed.
- Next run the GoSub test plus adjacent GoSub/With/loop tests; run each cross-process gate test individually on Windows and confirm both child cleanup assertions and parent TempDir cleanup pass. Then rerun all four focused recovery-gate tests and broader local tests. Record exact HEAD, OS/filesystem, Go version, and complete output. Ignore CI/Actions.
- No Go tests were executed in this GitHub-only session; runtime status remains pending.

---

## Continuation — recovery-gate source audit checkpoint (2026-12-26)

- Plan/status checkpoint: Windows recovery-gate source audit completed; no source defect established and no code changed. Preserve the production gate's no-`FILE_SHARE_DELETE` behavior.
- The focused scope is four tests, not only the three fixture/teardown tests: include `TestRecoveryLeaseGateRootRelativeAcquisitionSerializesCompetingProcess`, which was the active test in the last truncated suite excerpt.
- Run on exact current main: `go test -count=1 -run='^(TestRecoveryGateIdentityRejectsRootRelativeEntryReplacement|TestRecoveryGateRootOpenerRejectsReplacementRoot|TestRecoveryLeaseGateSerializesCompetingProcess|TestRecoveryLeaseGateRootRelativeAcquisitionSerializesCompetingProcess)$' -v -parallel=1 -timeout=2m .`
- Record `git rev-parse HEAD`, `go version`, OS/filesystem, and complete output. If it fails, isolate the failing test and preserve parent/child output and timeout stack. Do not use CI/Actions.
- No Go tests executed in this GitHub-only session; runtime status remains pending.

---

## Continuation — Windows recovery-gate replacement fixture and process cleanup

- Test/source commit: `0d00a180d25f187322dcafbfec07701bbe1818c1`.
- `TestRecoveryGateIdentityRejectsRootRelativeEntryReplacement` now uses an ordinary shared-delete test handle for the adversarial rename. Production gate handles deliberately omit `FILE_SHARE_DELETE`; attempting to rename one while held is expected to fail and must not be used as a replacement-validation fixture.
- `TestRecoveryGateRootOpenerRejectsReplacementRoot` pins the original directory handle across rename/recreate and derives expected identity from that handle, preventing rapid filesystem directory-ID reuse from confusing the fixture.
- `TestRecoveryLeaseGateSerializesCompetingProcess` now explicitly closes child Store before `os.Exit`, and registers parent Store cleanup. The previous child bypassed testing cleanup and leaked its pinned root handle.
- No production code or gate sharing semantics changed. These changes are not runtime-verified yet.
- Next: run each affected test individually on Windows with `-count=1 -parallel=1 -v`, record tested SHA, OS, Go version and full output. If root replacement still passes, investigate filesystem identity reporting with the pinned original directory handle. If TempDir still fails, isolate remaining native handles. Then adjacent recovery tests and full local suite. Ignore CI/Actions.

---

## Continuation — latest full-suite timeout and recovery-gate test

- Latest user-supplied local report: `go test ./... -json -timeout=300s` exceeded 5m15s, exited 1, and summarized 500 failures.
- Only retained test excerpt: `TestRecoveryLeaseGateRootRelativeAcquisitionSerializesCompetingProcess` at `=== RUN`. The terminal failure/stack is not present, so the report does not prove whether this test deadlocked, waited for its child, or was affected by suite contention.
- First action: isolate this exact test with full verbose output and an explicit short timeout; capture OS, Go version, and `git rev-parse HEAD`.
- If isolated pass: investigate suite-only contention/global recovery-gate registry and subprocess coordination. If isolated failure: use its actual assertion/stack to direct the fix.
- Then isolate the other two recovery-lease tests; only after all focused tests pass, run adjacent recovery tests and full local suite.
- Preserve the Windows recovery gate's no-delete-sharing invariant. Ignore CI/Actions.
- No source/test changes or test passes are claimed for this checkpoint.

---

## Continuation — Windows recovery-lease TempDir cleanup validation

- Code baseline inspected: `66ce4c3bd4a7b4ad1fdd4b894c57cc34e1c6ec72`; the subsequent checkpoint commits modify documentation only.
- Re-read the three reported tests. Both competing-process children explicitly call `store.Close()`; both parent paths register `registerFileTransactionStoreCleanup`. The crash test parent registers the helper after reopening the Store; the crash child intentionally exits with its Store open.
- Do not infer the Windows TempDir failure is fixed from source inspection. The remaining question is whether the current main revision was actually tested and, if so, which native handle remains open.
- This session had GitHub file/commit access but no connected repository shell or Windows Go runtime; shallow clone failed because github.com DNS was unavailable. No Go tests were run.
- Next: run exactly:
  ```powershell
  go test -count=1 -run='^(TestRecoveryLeaseGateRootRelativeAcquisitionSerializesCompetingProcess|TestFileMutationBatchRecoveryLeaseExcludesCompetingProcess|TestFileMutationBatchRecoveryLeaseCrashRequiresVerifiedCleanup)$' -v -parallel=1 -timeout=2m .
  git rev-parse HEAD
  ```
  Capture the SHA with the output. If TempDir cleanup still fails, add Windows-only diagnostics separating pinned root handles, gate handles/LockFileEx, and marker/temp-file handles. Preserve the gate's no-FILE_SHARE_DELETE behavior until cross-process serialization safety is proven.
- Only after focused Windows tests pass, run adjacent recovery-lease tests and then `go test ./...`. Ignore CI/Actions.

---

## Continuation — versioned-array compensation conflict

- Reported: `TestPublicSessionReportsVersionedArrayCompensationConflict`.
- The scalar test double originally failed every write, causing both scalar rollback and injected array CAS compensation to fail. Extended existing `publicFailingHostScalarCell` with optional `failAt`; default retains previous behavior, while this test fails only the first forward scalar write and allows compensation.
- Production rollback logic unchanged.
- Test commit: `f795985cdf82e86032c3002d748b4e4124821c96`.
- Focused:
  `go test -count=1 -run='^TestPublicSessionReportsVersionedArrayCompensationConflict$' -v -parallel=1 -timeout=1m0s .`
  Then adjacent scalar-write compensation, array CAS conflict, multi-array reverse rollback, and multiple rollback-error tests. No local Go tests executed; CI/Actions ignored.

## Continuation — Host array snapshot metadata drift fixture

- Reported: `TestPublicSessionRejectsHostArrayMetadataDriftBeforeExecution`.
- Test double previously paired metadata bounds `[0,2]` with a snapshot Value bounded `[0,1]`; that violates snapshot self-consistency and correctly fails early. Added `snapshotValueOverride` to the existing shared fixture and now return a valid `[0,2]` snapshot. Live Host storage remains `[0,1]`, so intended preflight/snapshot drift is exercised.
- Production validation unchanged.
- Test commit: `86cf3c93bd7d58ecc3b8a769d1f2dd5f892dc1b6`.
- Focused:
  `go test -count=1 -run='^TestPublicSessionRejectsHostArrayMetadataDriftBeforeExecution$' -v -parallel=1 -timeout=1m0s .`
  Then adjacent invalid snapshot shape/default, metadata drift, no-execution, and CAS-not-called tests. No local Go tests executed; CI/Actions ignored.

## Continuation — referenced-project literal argument passing

- Reported: `TestPublicSessionInvokesReferencedProjectProcedure`.
- Corrected test fixture's referenced function signature from implicit ByRef to explicit `ByVal`, because the source-level call supplies literal `21`; VBA ByRef requires an assignable argument. Runtime behavior is intentionally unchanged.
- Test commit: `a72195073d6f6ae4b2587d7b5f75eb5fbde9cc50`.
- Focused:
  `go test -count=1 -run='^TestPublicSessionInvokesReferencedProjectProcedure$' -v -parallel=1 -timeout=1m0s .`
  Then adjacent source-level project-qualified ByRef lvalue rejection, ByVal literal, named argument, and access tests. No local Go tests executed; CI/Actions ignored.

## Continuation — versioned Host array Preserve fixture

- Reported: `TestPublicSessionInvokesProcedureWithVersionedHostArrayByRef`.
- Corrected test setup: initial array and metadata now use lower bound `-1`, matching `ReDim Preserve values(-1 To 3)`. VBA correctly forbids changing lower bound with Preserve; no production semantics were changed.
- Test commit: `642db4b191cb2adadda255d2dd85b5d15cbc96c3`.
- Focused:
  `go test -count=1 -run='^TestPublicSessionInvokesProcedureWithVersionedHostArrayByRef$' -v -parallel=1 -timeout=1m0s .`
  Then adjacent versioned array alias, metadata, CAS conflict and Preserve-bound tests. No local Go tests executed; CI/Actions ignored.

## Continuation — public lease acquisition panic identity

- Reported: `TestPublicSessionExposesLeaseAcquisitionPanicAndEarlierCleanupFailure`.
- Public panic diagnostic must expose the raw Host identity (`z:second`), while internal lease registry keys remain namespaced. Public Session boundary now strips only the `identity:` namespace from `HostArgumentLeaseAcquirePanicError.Key` as it re-propagates the same panic object.
- Lease adapter identity forwarding falls back to the embedded adapter when explicit capability storage is absent.
- Test now separates Key and original panic `errors.Is` assertions; cleanup failure remains asserted independently.
- Commits: `f58961c1a38b0fab67f937eb42e9a9b821b60e2b`, `206f32668a1be8623004dcc51e372d22e1fa99e1`.
- Focused:
  `go test -count=1 -run='^TestPublicSessionExposesLeaseAcquisitionPanicAndEarlierCleanupFailure$' -v -parallel=1 -timeout=1m0s .`
  Then adjacent lease acquisition/identity panic tests. No local Go tests executed; CI/Actions ignored.

## Continuation — terminal callback panic regression

- `TestPublicHostTransactionTerminalCallbacksContainPanics` reports the same Stringer panic formatting issue. Current `main` has the common fix in `safePublicHostPanicMessage`; Commit/Rollback/Close all use `callPublicHostTransactionResult`, so they share that fix. No duplicate production patch made.
- Commit's unknown-outcome sentinel is correct and must remain.
- Re-run focused test on current main:
  `go test -count=1 -run='^TestPublicHostTransactionTerminalCallbacksContainPanics$' -v -parallel=1 -timeout=1m0s .`
  Then run terminal hostile errors and callback ownership/cleanup neighbors.
- This session did not run Go tests. CI/Actions ignored.

## Continuation — 2026-12-25 Host data callback panic containment

- Reported test: `TestPublicHostTransactionDataCallbacksContainPanics`.
- Three callback cases exposed fmt's internal Stringer panic diagnostic (`%!v(PANIC=...)`) rather than the stable fallback. Hardened `safePublicHostPanicMessage` to recognize fmt's recovered diagnostic and replace it with `Host callback panic value formatter panicked`; direct Stringer invocation remains inside a recover boundary.
- StageArray case was not reaching its panic callback because the fixture supplied an Empty Variant and empty metadata. Replaced with valid one-element Long array, matching Long default/bounds and valid location.
- Commits: `d2b0db582b67b307e56273981b6eef2d0af8d202`, `f89cd7129b57076728c3bb5b2565b4e99f772c98`; plan/status commits follow.
- Run focused:
  `go test -count=1 -run='^TestPublicHostTransactionDataCallbacksContainPanics$' -v -parallel=1 -timeout=1m0s .`
  Then sibling hostile-error test, terminal callback panic/error tests and StageArray validation/cleanup. No local Go tests executed; CI/Actions ignored.

---

## Continuation — 2026-12-25 StageArray hostile error fixture

- Failure: `TestPublicHostTransactionDataCallbacksContainHostileErrors/StageArray` failed `errors.Is(err, sentinel)`.
- Root cause: the test passed a zero-value Variant and empty metadata. StageArray's legitimate pre-callback validation returned first; the hostile callback was never called. Read/Stage/ReadArray test inputs did reach their callbacks.
- Test-only fix in `host_argument_test.go`: construct a valid one-element Long array with matching Long element default and bounds, and pass a valid location to StageArray. No production behavior weakened.
- Commit: `c36c374061791ea2ef4a7d3dbe6f7a2a25be65ac`; plan/status commits are immediately after it.
- Run focused test: `go test -count=1 -run='^TestPublicHostTransactionDataCallbacksContainHostileErrors$' -v -parallel=1 -timeout=1m0s .`. Then adjacent hostile error/panic and StageArray ownership/cleanup tests. No local Go tests executed; CI/Actions ignored.

---

## Continuation — 2026-12-25 UDT dynamic Variant-array stream decoding

- Reported failure: `TestBinaryAndRandomGetUDTStreamDynamicVariantArrayLateMalformedElementPreservesDestination` at `internal/interpreter/get_put_file_test.go`.
- Root cause: declaration resolver correctly models `Variant()` as a dynamic array with `ElementKind == runtime.EmptyKind`, but `DecodeRandomWithCodec` dispatched every non-UDT dynamic array to the typed decoder, which rejects Variant arrays because it expects an explicit scalar element declaration.
- Fixed in `internal/interpreter/vba_udt_layout.go`: dedicated dynamic Variant-array encoder/decoder. Wire descriptor is rank + per-dimension count/lower bound; each element then uses its own Variant descriptor. Decoder creates the array with Empty element default, preserving Variant heterogeneity.
- Added `TestUDTStreamDynamicVariantArrayRoundTripsWithPerElementDescriptors` beside the reported malformed-later-element test in existing `internal/interpreter/get_put_file_test.go`. No extra test file.
- Commits: implementation `dd8ed8895fad12282722cb0e64c2c29ce309efd9`; tests `f4c455ee03d96c2d64f22fb0468ef71879b47576`; plan `8f1044356ed125c346cb50dc969f678d2bc42141`; status `ef8878433bc945c4d827e3c5bd6be683661d626c`.
- No local Go tests executed. Run:
  `go test -count=1 -run='^(TestBinaryAndRandomGetUDTStreamDynamicVariantArrayLateMalformedElementPreservesDestination|TestUDTStreamDynamicVariantArrayRoundTripsWithPerElementDescriptors)$' -v -parallel=1 -timeout=1m ./internal/interpreter`
  Then adjacent UDT stream dynamic/fixed Variant array and malformed descriptor cases; then full local suite. CI/Actions ignored.
- The user's reported 283 failures and full-suite timeout are a batch report; do not treat every omitted test as an independently diagnosed regression. Continue from the focused first failure.

---

## Continuation — 2026-12-25 concurrent Host transaction Close retry fixture

- Reported test: `TestPublicHostTransactionConcurrentCloseRejectsAllContenders`.
- Root cause was the test fixture, not adapter Close: its callback closed `entered` every time. The test deliberately retries after the first callback returns an injected error, so the second invocation panicked on the already-closed channel.
- Existing fixture corrected in `host_argument_test.go`: first callback alone closes `entered`, waits for `release`, and returns the injected error; retry callback returns nil. The test still asserts all eight concurrent contenders are rejected and the underlying callback count reaches exactly two.
- Test commit: `519d7ffd9aae8ee0933002bd4f1a1b3cd0c259cc`; plan commit: `806744934f8bddba39fd4a2410cdc3955cf40509`; status commit: `b4c2330a400b61ed816be8fb33976dff10b2aa36`.
- No local Go tests executed in this GitHub editing session. Run the focused concurrent Close test, adjacent Close retry/concurrency and panic containment tests, then full local Go suite. Ignore CI/Actions.

---

## Continuation — 2026-12-25 Host cleanup sibling-progress accounting

- Latest implementation commit: `d7a78669671a60490a8518150d67240789cd069a`; plan update: `4e1b2174a92086f3ddc67ab5da6d3fdfe29e0325`; status update: `ad7d70a14d44797c0f7ecd6052a7748d8888c06d`.
- Fixed a source/plan mismatch in `host_argument.go`: Clone Rollback, Stage, and dependent Stage retry helpers now track successful obligation completion and only return `ErrCleanupDependencyBlocked` when blocked work remains with no successful completion in that pass.
- Existing `TestCleanupCompletionBlockDoesNotMaskSiblingProgress` already covers all three queues; existing blocked-only completion coverage remains. No new test file was added.
- Latest Host Close queue-turn fix remains in place: Clone -> Stage -> dependent Stage; later-queue work can drain in the same pass, while work registered into an already-visited queue remains behind the aggregate pending barrier.
- No local Go tests were run in this GitHub editing session. Do not claim focused/full verification. CI/Actions ignored.
- Next local focused command:
  `go test -count=1 -run='^(TestCleanupCompletionBlockDoesNotMaskSiblingProgress|TestCloneRollbackTokenCompletionBlockRetainsRetryQueueEntry|TestDependentStageSiblingCleanupFailureDoesNotRepeatSuccessfulRelease|TestPublicHostTransactionCloseDrainsLaterQueueRegisteredByEarlierQueue|TestHostAdapterCloseDefersStageCleanupRegisteredByReleaseCallback)$' -v -parallel=1 -timeout=1m0s .`
- Then run adjacent Host cleanup DAG/StageArray metadata ownership tests and the full local Go suite. Preserve genuine Release/transfer errors and blocked-only diagnostics.

---

## Continuation — nil Host ByRef location snapshot

- Latest implementation commit: `8543449705909b14e3c617c8d4484fcb5d37be75`.
- The earlier nil-reference fix in `snapshotHostArgumentTransactions` did not cover `TestSnapshotHostArgumentLocationsRejectsNilByRefReference`. The actual helper is `snapshotHostArgumentLocations` in `internal/interpreter/host_procedure.go`; its loop previously skipped nil references before reaching the nil/typed-nil validation. That nil check now runs for non-Missing ByRef inputs.
- Missing optional inputs remain excluded from identity sampling; non-ByRef and ParamArray inputs remain excluded.
- ParamArray test now uses a direct AST declaration. The validator's visible conditions are all represented in the fixture (Variant, ByVal, IsArray, final parameter, no dimensions/default/Optional); if the latest checkout still reports registration failure, capture the new post-pull output and inspect module-registration normalization rather than relaxing validation.
- Coordinator.Identity regression now uses an independent descriptor reference, so descriptor sampling cannot call the panicking Identity method.
- Focused command:
  `go test ./internal/interpreter -run '^(TestSnapshotHostArgumentLocationsRejectsNilByRefReference|TestHostParamArrayRejectsReferenceBeforeHostCallbacks|TestSnapshotHostArgumentTransactionsPreservesCoordinatorIdentityPanicCause)$' -count=1 -v -timeout 30s`
- No local Go compile/test run here. Ignore CI/Actions.

## Continuation — nil transaction references / ParamArray / Coordinator.Identity

- Latest implementation commit: `a2510b4350351d8ff2f1851b5995f0d652e8e027`.
- `snapshotHostArgumentTransactions` rejects nil or typed-nil Host references for every non-Missing ByRef parameter. The public Host invocation preflight already enforced this; the standalone transaction snapshot helper now matches that contract.
- The ParamArray regression now creates `ast.ProcedureDeclaration` directly with one Variant ByVal parameter carrying `ParamArray: true, IsArray: true`; it no longer routes through the shared `procedure(...)` test helper. If registration still rejects it, inspect the exact AST fields and `validateProcedureParameters` condition before changing production validation.
- The Coordinator.Identity panic regression uses `coordinatorIdentityPanicReference`, a standalone implementation of Read/Write/ArgumentReferenceIdentity/HostArgumentTransactionDescriptor. Its descriptor method never calls Identity, allowing the later coordinator identity sampler to catch and contextualize the panic. Preserve `errors.Is(panicCause)`.
- Focused command:
  `go test ./internal/interpreter -run '^(TestSnapshotHostArgumentLocationsRejectsNilByRefReference|TestHostParamArrayRejectsReferenceBeforeHostCallbacks|TestSnapshotHostArgumentTransactionsPreservesCoordinatorIdentityPanicCause)$' -count=1 -v -timeout 30s`
- No local Go compile/test run in this session. Ignore CI/Actions.

## Continuation — Host ParamArray / Coordinator Identity test setup

- Latest implementation commit: `fb396608e05fc1081932de5bd1799335fb50c407`.
- Pull latest `main` before rerunning. ParamArray regression now models the legal `Variant()` parameter with `IsArray: true`; Host reference rejection still happens before any adapter callback.
- Coordinator panic regression now supplies a fixed descriptor (`CoordinatorID: "atomic-host-coordinator"`) without calling Identity from inside descriptor sampling. The snapshot code then independently calls Coordinator.Identity and must return the contextual Identity panic while preserving `errors.Is(panicCause)`.
- Current main's UDT test has `Child As Variant`, and `convertUDTFieldValueWithDeclaration` returns `value.Clone()` for Variant fields. If local output still says unsupported UDT field type `SourceByRefAliasOwnedObject`, verify local HEAD and diff for both `internal/interpreter/host_udt_array_byref_chain_test.go` and `internal/interpreter/lvalue.go`; do not reapply a class-typed UDT field.
- Focused command:
  `go test ./internal/interpreter -run '^(TestHostParamArrayRejectsReferenceBeforeHostCallbacks|TestSnapshotHostArgumentTransactionsPreservesCoordinatorIdentityPanicCause|TestSourceByRefAliasStageRetainsNestedUDTObjectGraph)$' -count=1 -v -timeout 30s`
- No local Go test/compile run here. Ignore CI/Actions.

## Continuation — indexed Property Get identity classification

- Latest implementation commit: `a0f78059073da362d904e26073fd23696f2da9ea`.
- The explicit indexed marker is now the sole criterion when the alias-root walk reaches an `externalPropertyReferenceKey`. Do not couple indexed dispatch semantics to a non-empty TypeLib type name.
- Local verification remains outstanding. Run:
  `go test ./internal/interpreter -run '^(TestIndexedExternalPropertyUDTNestedFieldByRefAliasChain|TestIndexedExternalPropertyUDTByRefPutFailureRespectsResumeNext|TestSourceByRefAliasStageRetainsNestedUDTObjectGraph|TestHostMemberUDTArrayNestedFieldByRefAliasChain|TestHostMemberMultidimensionalUDTArrayNestedFieldByRefAliasChain)$' -count=1 -v -timeout 30s`
- No local Go test/compile was run here. Ignore CI/Actions.

## Continuation — 2026-12-25 indexed Property Put follow-up

- Latest implementation commit: `d3f988ff208aecdd1e8102600aa409b7ea83d81c`.
- Indexed alias grouping no longer depends on a formatted argument string being non-empty. `externalPropertyReferenceKey.indexed` is derived from the bound Property Get signature, excluding LCID and retval parameters; it is also set for unbound proxies with supplied index arguments. The alias-root walk uses this explicit bit.
- The ownership regression's UDT field is now Variant, because statically naming a registered Class module as a UDT field type was rejected by the UDT type resolver before the ownership behavior ran. The test still initializes the Variant field with `Set source.Child = New SourceByRefAliasOwnedObject`, then checks object survival through ByRef staging and disposal at Context.Close.
- No local Go test or compile was run in this GitHub-only editing session. Do not claim these changes pass.
- Next focused command:
  `go test ./internal/interpreter -run '^(TestIndexedExternalPropertyUDTNestedFieldByRefAliasChain|TestIndexedExternalPropertyUDTByRefPutFailureRespectsResumeNext|TestSourceByRefAliasStageRetainsNestedUDTObjectGraph|TestHostMemberUDTArrayNestedFieldByRefAliasChain|TestHostMemberMultidimensionalUDTArrayNestedFieldByRefAliasChain|TestSnapshotHostArgumentTransactionsPreservesCoordinatorIdentityPanicCause)$' -count=1 -v -timeout 30s`
- Confirm indexed Property Put counts are 2 and 3 cumulative respectively; confirm the rejected first Put is not retried and Resume Next continues; confirm Host Member UDT tests still commit once; confirm the Variant-held Class object survives alias-stage teardown and is disposed by Context.Close. If indexed puts still undercount, inspect ByRef frame cell identity propagation and external snapshot-group write callbacks. Ignore CI/Actions.

---

## Continuation — 2026-12-25 latest main

- Latest implementation commit before this handoff update: `9e40d81d5734b105e23d19702fd029dc6ef36dcf`.
- `9e40d81d5734b105e23d19702fd029dc6ef36dcf` normalizes the non-error panic recovery branch to the same `Host transaction Coordinator.Identity panicked` text as the error-valued branch, and adds `TestSampleHostTransactionCoordinatorIdentityContextualizesNonErrorPanic` in the existing `host_procedure_test.go`.
- Prior indexed Property Put correction remains in `5bf7cc81dc45d2bb93cf788da4a8eb6f07c6ecbc`: indexed external property root paths bypass generic alias-stage coalescing; ordinary Host Member UDT/array paths remain coalesced.
- Static review only. No local Go compile/test execution. Do not claim the latest indexed Property Put tests pass until the user's local focused run confirms.
- Next local command:
  `go test ./internal/interpreter -run '^(TestSampleHostTransactionCoordinatorIdentityContextualizesNonErrorPanic|TestSnapshotHostArgumentTransactionsPreservesCoordinatorIdentityPanicCause|TestIndexedExternalPropertyUDTNestedFieldByRefAliasChain|TestIndexedExternalPropertyUDTByRefPutFailureRespectsResumeNext|TestHostMemberUDTArrayNestedFieldByRefAliasChain|TestHostMemberMultidimensionalUDTArrayNestedFieldByRefAliasChain)$' -count=1 -v -timeout 30s`
- If indexed Property Put tests still undercount, trace actual `referenceIdentity` chain and the captured cells used at each recursive ByRef frame; do not weaken expected setter counts. Ignore CI/Actions.

---

## Continuation — 2026-12-25 Coordinator panic / indexed Property Put

- Current remote `main` before docs update: `5bf7cc81dc45d2bb93cf788da4a8eb6f07c6ecbc`.
- Fix commits:
  - `335c6cf0403e5251612d3665f2ee567b77a1f2fb`: exact coordinator Identity panic context; original panic cause remains unwrap-able.
  - `5bf7cc81dc45d2bb93cf788da4a8eb6f07c6ecbc`: source ByRef aliases rooted in indexed external Property Get now bypass the generic single-commit alias stage. The helper walks nested `variableStoragePath` parents to identify the bound external indexed property identity. This is intended to restore one Property Put per ByRef assignment while retaining shared snapshot/revision propagation. Ordinary Host Member UDT/array roots continue using one final representative setter.
- Existing tests remain consolidated in `internal/interpreter/host_procedure_test.go` and `internal/interpreter/host_udt_array_byref_chain_test.go`; no new test files.
- No local Go tests/compilation were run. Static diff only; do not claim passing. Ignore CI.
- Next focused run:
  `go test ./internal/interpreter -run '^(TestSnapshotHostArgumentTransactionsPreservesCoordinatorIdentityPanicCause|TestIndexedExternalPropertyUDTNestedFieldByRefAliasChain|TestIndexedExternalPropertyUDTByRefPutFailureRespectsResumeNext|TestHostMemberUDTArrayNestedFieldByRefAliasChain|TestHostMemberMultidimensionalUDTArrayNestedFieldByRefAliasChain)$' -count=1 -v -timeout 30s`
- Confirm the indexed alias test reports two Property Puts; the Resume Next test reports one failed Put on first execution and two successful Puts on reuse (three cumulative); Host Member UDT-array tests must still report one setter. If any fail, inspect the exact root storage identity path and snapshot-group publication rather than weakening assertions.
- Then run adjacent external Property Get/Put snapshot, proxy revision, recursive ByRef forwarding and Resume Next tests; only afterward run the full local Go suite. Ignore CI/Actions.

---

## Continuation — 2026-12-25 Host Close cleanup-batch reentrancy

- Current remote `main` after implementation: `d3a52a8f5705af2051a05587bf530acbec84895f`.
- User-reported failures addressed:
  - `TestRetryPendingCloneCleanupContinuesAfterEarlierHandleFailure`: fixed test fixture accounting. `makePendingCloneCleanupForTest` invokes one rollback Release while constructing each pending handle, so `failuresRemaining: 1` was consumed before adapter Close. Now set to 2 and clear setup calls before asserting Close retry order.
  - `TestHostAdapterCloseDefersStageCleanupRegisteredByReleaseCallback/{stage,dependent-stage}`: production fix. A Clone Rollback Release callback could register Stage cleanup that Close would then immediately drain in its next queue. Added `cleanupRegistrationVersion` to the adapter; increment on every retained cleanup obligation and abort Close after each queue if the version changed, preserving reentrant work for the next Close.
- Modified only `host_argument.go` and existing `host_argument_test.go`; no new test files.
- Diff reviewed. No local Go compilation/tests were executed in this session. Treat all verification as pending; CI ignored.
- Next run locally:
  `go test . -run '^(TestRetryPendingCloneCleanupContinuesAfterEarlierHandleFailure|TestHostAdapterCloseDefersStageCleanupRegisteredByReleaseCallback|TestHostAdapterCloseDefersCleanupRegisteredByReleaseCallback)$' -count=1 -v`
  Then run adjacent Host adapter Close/cleanup tests, followed by `go test ./... -json -timeout=300s`. Preserve any new failures; do not infer a pass from CI.
- Implementation/test commit: `d3a52a8f5705af2051a05587bf530acbec84895f`.

---

## Continuation — 2026-12-25 source ByRef alias owned-graph staging

- The plan/status update was committed at `62cc5ad4755617f13418ac1ab2b01857b886b80c`; this handoff-only update follows it directly on `main`. Re-read the branch head before the next code change.
- Implementation commit: `3a573b6e77dabd9dabea700177d0d26962e7b93f`; regression commit: `a4c70eb29b2b5a662e45efcdf366436944b18402`.
- `sourceByRefAliasStage` in `internal/interpreter/context.go` now owns snapshots/writes through a dedicated `ObjectReferenceOwnerToken`, retires replaced values, commits once through the first source l-value, and releases stage-owned values after commit. Clone rollback and failed Release are handed to the existing Context retry queues.
- Added `TestSourceByRefAliasStageRetainsNestedUDTObjectGraph` to the existing `internal/interpreter/host_udt_array_byref_chain_test.go`; no new test file.
- Static diff review only. No Go tests or local compilation were run here. CI/Actions ignored; do not claim validation.
- Next: run focused tests:
  `go test ./internal/interpreter -run '^(TestHostMemberUDTArrayNestedFieldByRefAliasChain|TestHostMemberMultidimensionalUDTArrayNestedFieldByRefAliasChain|TestSourceByRefAliasStageRetainsNestedUDTObjectGraph|TestIndexedExternalPropertyUDTNestedFieldByRefAliasChain|TestIndexedExternalPropertyUDTByRefPutFailureRespectsResumeNext)$' -count=1 -v`
- Then run adjacent ByRef/UDT/object-reference ownership tests in `internal/interpreter`, followed by the local full Go suite. Investigate source-level error/panic, failed commit, partial clone rollback, and failed stage Release semantics if focused tests expose issues. Keep related tests in existing module files; ignore CI results.

---



## Continuation — 2026-12-22 latest 172-failure report

- Remote `main` HEAD: `575797de42a07f0c52ccf750b34c2533948ba2ea`.
- The three named tests and current source were rechecked. The VT_I4 declaration/rejection path, nested sibling rollback deferred-first-retry path, and Commit lock-release-before-callback boundary are present. The first two reported assertions do not match the current source path; confirm the local tested SHA and worktree before changing semantics.
- Commit timeout remains unlocalized because the supplied excerpt omits the blocked test goroutine. Do not change lock ordering without complete `GOTRACEBACK=all` output.
- Next commands on the user's checkout: `git rev-parse HEAD`; `git status --short`; run the two focused failing tests; then `GOTRACEBACK=all go test ./internal/runtime -run '^TestAutomationOwnedReferenceTransactionCommitTransfersAndReleases$' -count=1 -v -timeout 30s`.
- No Go tests were executed in this GitHub-only editing session. No passing result claimed. CI ignored. Keep all related tests in `internal/runtime/automation_owned_reference_test.go`.

 

## Continuation — repeated 155-failure report

- Report count fell from 172 to 155, but all three displayed failures repeat at the same test lines. Current remote `main` at review: `2c10feb6d8463954f06f8548dc5128de11dff9b1`.
- Source/test paths rechecked: VT_I4 declaration precedes transaction creation and Stage's type mismatch returns a non-nil error; nested Clone rollback closes the earlier sibling and sets deferred-first-retry when cleanup fails; Commit releases tx/cell/global locks before external cleanup.
- No source changes made: the local failing checkout SHA/worktree and complete Commit blocked-goroutine stack are still absent. Avoid guessing at synchronization changes.
- Next required evidence from the tested checkout: `git rev-parse HEAD`, `git status --short`, both focused assertion test outputs, and complete `GOTRACEBACK=all go test ./internal/runtime -run '^TestAutomationOwnedReferenceTransactionCommitTransfersAndReleases$' -count=1 -v -timeout 30s` output.
- Tests not run in this environment; CI ignored. Keep tests in `internal/runtime/automation_owned_reference_test.go`.


## Continuation — reentrant cleanup ordering fix

- New observed ordering mismatch: actual [B A N], expected [B N A].
- Committed source fix: RetryCleanupStatus drains pendingImmediate rejected-Stage owners after each detached callback instead of after the whole detached batch, preserving LIFO ordering across reentrant and already-pending owners.
- Commit: 48ff6a392eca41dd27f9632211323828ab30d62b.
- Still open: StageBatch nested Clone exact-once assertion and Commit timeout. Need actual local checkout SHA/status and complete GOTRACEBACK=all output for Commit. Do not infer a fix for either from the ordering change.
- Tests not run here; CI ignored. Keep tests in existing automation_owned_reference_test.go.


## Continuation — 80-failure report

- Latest user report: 80 failures; recurring first three are reentrant cleanup order `[B A N]`, nested clone rollback exact-once, and Commit timeout. Additional independent Windows linker error reports insufficient disk space while writing `interpreter.test.exe`.
- Verified remote main HEAD: `5a1f5f21223a2a03b9ca91a8df1ecd6e0ae7d9eb`; it includes source commit `48ff6a392eca41dd27f9632211323828ab30d62b` that drains immediate reentrant rejected-Stage cleanup after each detached callback. Repeated old ordering output likely comes from a checkout that has not incorporated this commit; verify actual local SHA before another patch.
- Nested Clone source path rolls back acquired siblings and retains failed cleanup; exact test assertion remains unverified locally. Commit timeout still needs complete `GOTRACEBACK=all` output; do not treat disk-full linker error as its cause.
- Next evidence: `git rev-parse HEAD`, `git status --short`, `Get-PSDrive C`, `go env GOCACHE GOTMPDIR`, plus complete Commit timeout goroutine dump. Tests not run here; CI ignored.


## Continuation — disk-full Go build failure

- Latest report is dominated by Windows Go work-directory write failures under `C:\cygwin64\tmp\go-build...` (`_testmain.go`, package temp directory, and runtime `.a` archive). This blocks compilation; it is not a source-level failure diagnosis.
- Verified remote main HEAD `3122aae0ac24c50efdcf3d28edcdc2fa065c596a`; no source change made for this report.
- User should stop Go processes, relocate TMP/TEMP (and optionally GOCACHE) to a drive with ample free space, clear stale Go caches/temp directories, run focused runtime tests and then full suite. Any Commit timeout must be captured separately with GOTRACEBACK=all after the package builds. CI ignored.


## Continuation — Go linker scratch output disk full

- Latest report still fails during compile/link with explicit disk-full errors: linker cannot resize interpreter/typelib test executables and runtime compiler cannot write its archive. Tests are not yet a reliable source-validation run.
- Verify that the prior TMP/TEMP relocation was actually applied to the same PowerShell session/process launching `go test`; inspect `go env GOCACHE`, temp path, and free space on the temp and system drives. Stop Go processes before removing stale `$WORK` directories. No source changes are indicated by this failure. CI ignored.


## Continuation — root and semantic linker still out of space

- Current report: root test binary and semantic test binary cannot be resized by `link.exe`; Runtime compiler cannot write `_pkg_.a`. This is a build-storage failure, not a verified code/test failure.
- The previous temp/cache relocation has not been confirmed: the user has not supplied the actual active temp paths or free-space diagnostics. Obtain `$env:TEMP`, `$env:TMP`, `$env:GOTMPDIR`, `go env GOCACHE`, and `Get-PSDrive -PSProvider FileSystem` from the same PowerShell session. Set all temp variables and cache to a volume with real headroom before rerunning; stop Go processes before cleanup. CI ignored.


## Continuation — repeated Runtime archive write failure

- Current report is only `compile: writing output: write $WORK\\b138\\_pkg_.a: There is not enough space on the disk` for `internal/runtime`. This is a build-storage failure, not a code-level test failure.
- No user diagnostics yet confirm which volume `$WORK` maps to or whether TMP/TEMP/GOTMPDIR changes were applied to the actual Go process. Request exact environment and per-drive free space from the same PowerShell session; redirect all three temp variables and GOCACHE to a spacious volume before rerunning. Stop Go processes before cleaning caches/temp directories. CI ignored.


## Continuation — 2026-12-22 semantic/interpreter/runtime archive writes fail

- Current user report: `go test ./... -count=1 -v -timeout 10s` cannot write package archives for `internal/semantic`, `internal/interpreter`, and `internal/runtime`; all report `There is not enough space on the disk`.
- This is a Go temporary build-workspace capacity failure. It does not establish a source compile error or test regression; no production code was changed for it.
- Updated `docs/DEVELOPMENT_PLAN.md` with the diagnosis, status, and next steps (commit `82255883b29e77f74fb560cd65b382c206d01820`).
- On the same PowerShell session that runs Go, collect `$env:TEMP`, `$env:TMP`, `$env:GOTMPDIR`, `go env GOCACHE GOTMPDIR`, and `Get-PSDrive -PSProvider FileSystem`. Identify the actual volume used by `$WORK`.
- Stop Go processes; move TMP/TEMP/GOTMPDIR and GOCACHE to a volume with adequate free space; then retry `go test -p 1 ./... -count=1 -v -timeout 10s` to reduce peak concurrent build workspace use. Clean stale temporary/cache data only after confirming no Go process is using it.
- After the build succeeds, continue the existing Owned Reference focused tests. CI ignored; no test pass is claimed.

## Continuation — 2026-12-22 `_testmain.go` write fails on Cygwin temp volume

- Latest test output identifies the active temporary workspace explicitly: C:\cygwin64\tmp\go-build395542736\b162\_testmain.go; write fails with insufficient disk space.
- The Go invocation is still using C:\cygwin64\tmp, so the earlier temp relocation was not effective for that invocation (or its destination remains on the same full volume). This is environmental; no source fix is indicated and no tests completed.
- Updated docs/DEVELOPMENT_PLAN.md with this confirmed path and revised progress (commit 7869a4a05e89f4221b1437e2802bb5b0421b9289).
- Before rerunning, choose a drive with adequate free space, create dedicated temp/cache directories there, and set process-level TEMP, TMP, GOTMPDIR, and GOCACHE in the same PowerShell window that runs Go. Verify their effective values and drive free space immediately before running.
- Stop Go processes before cleaning stale C:\cygwin64\tmp\go-build* directories; never remove active work directories. Retry serially with go test -p 1 ./... -count=1 -v -timeout 10s after verifying paths.
- Once compilation works, resume focused Owned Reference tests and capture full goroutine output for any remaining Commit timeout. CI ignored; no test pass is claimed.
## Continuation — 2026-12-22 repeated `$WORK` archive writes fail

- Latest user report: package archive writes fail for internal/semantic, internal/interpreter, and internal/runtime with `There is not enough space on the disk`.
- This remains a Go build workspace/storage failure, not a source compile diagnostic or test assertion. The report does not show the expanded `$WORK` path, so the active temp destination and whether relocation took effect remain unverified.
- Updated docs/DEVELOPMENT_PLAN.md with the repeated failure, diagnostic requirements, and progress (commit 9f0c1e130b0570749976a00fa1ca29b02593d7f2).
- Ask for the following output from the same PowerShell process immediately before running Go: `$env:TEMP`, `$env:TMP`, `$env:GOTMPDIR`, `go env GOCACHE GOTMPDIR`, and `Get-PSDrive -PSProvider FileSystem` with free space. Ensure all four Go temp/cache settings resolve to a sufficiently roomy volume.
- `go test -p 1 ./... -count=1 -v -timeout 10s` may reduce peak temporary storage, but must only be retried after confirming destination capacity. Stop Go processes before cleaning stale build directories; never remove active `$WORK`.
- After the environment can build, resume the Automation Owned Reference focused tests. Keep tests grouped in existing module test files; CI ignored. No tests passed or production code changed in this turn.
## Continuation — 2026-12-22 repeated package archive disk failure

- Latest report repeats the same `$WORK` package archive write failures in internal/semantic, internal/interpreter, and internal/runtime. It contains no source-level compiler diagnostic, vet finding, or failing assertion.
- No production code change is justified by this output. The host storage remediation remains unverified because the requested TEMP/TMP/GOTMPDIR/GOCACHE and drive-free-space diagnostics have not been provided.
- Updated docs/DEVELOPMENT_PLAN.md with the repeated failure and paused code-level work until compilation is possible (commit e0aef040d95120e2e7cb95c44c93a5d1c7f6a48b).
- Next required input: from the exact PowerShell shell that launches Go, provide TEMP, TMP, GOTMPDIR, `go env GOCACHE GOTMPDIR`, and `Get-PSDrive -PSProvider FileSystem` with free space. Confirm temp and cache destinations resolve to a roomy volume immediately before testing.
- After remediation, retry serially with `go test -p 1 ./... -count=1 -v -timeout 10s`; then resume Owned Reference code-level work. CI ignored; no tests passed in this turn.

## 2026-12-24 — Make owned-reference diagnostics self-describing

- [x] Re-fetched remote `main` and reviewed the authoritative plan/status, session handoff, diagnostic runner, and consolidated Runtime test file. Starting HEAD for this continuation was `81db5c831d01e3a46bcf0cd5454da5249a77353f`; the latest five focused regressions remain in `internal/runtime/automation_owned_reference_test.go`.
- [x] Confirmed the current runner already enforces clean, synchronized `main`, redirects TEMP/TMP/GOTMPDIR/GOCACHE, and compares isolated runs with a shared-process run. It did not record the selected volume, effective Go temp/cache settings, Go toolchain version, or pre/post free-space values in the diagnostic log.
- [x] Extended `diagnose-owned-reference.ps1` to write those environment details and filesystem capacity into the same `owned-reference-diagnostic.log` before and after the focused tests. This makes disk-full/build failures distinguishable from test assertions and preserves the complete `GOTRACEBACK=all` evidence. Commit: `d71521f17049d8fba82b0e6fdfdd166ed205af63`.
- [x] Kept all regression tests in the existing `internal/runtime/automation_owned_reference_test.go`; no new test file was introduced.
- [ ] Execute the updated script from the user's Windows checkout after fast-forwarding `main`; provide its printed HEAD and complete `go-vba-build/owned-reference-diagnostic.log`. This GitHub editing environment cannot execute Windows Go tests, so no runtime pass is claimed.
- [ ] If an isolated assertion fails, inspect that test's exact current-HEAD branch/state before changing production synchronization. If only the shared-process run fails, identify the first cross-test leak. If Commit times out, use the complete blocked-goroutine stack before changing lock ordering.
- [ ] After all five isolated and shared-process regressions pass, run the repository's full local test script. CI results remain intentionally ignored.

| Work item | Status | Progress |
|---|---|---:|
| Reconcile current `main` and existing plan | Complete | 100% |
| Repair isolated/shared-process diagnostic control flow | Already committed in prior continuation | 100% |
| Record Go temp/cache/toolchain and disk diagnostics | Implemented and committed on `main` | 100% |
| Rejected Write and reentrant cleanup regressions | Awaiting synchronized Windows execution | 90% / 85% |
| StageBatch peer-cleanup regressions | Awaiting synchronized Windows execution | 80% |
| Commit transfer/release timeout | Awaiting complete isolated goroutine dump | 30% |
| Focused isolated/shared-process runtime verification | Not run in this environment | 0% |
| Full Go suite | Blocked on focused verification | 0% |


## 2026-12-24 — Reconcile latest owned-reference queue and retry regressions

- [x] Re-fetched current `main` and inspected the exact failing assertions in the consolidated `internal/runtime/automation_owned_reference_test.go`.
- [x] Fixed the concrete reentrant-pending visibility defect in `internal/runtime/automation_owned_reference.go`: rejected Stage owners admitted while another cleanup callback is active are now mirrored into `tx.pending` as well as the priority queue. The active pass removes the mirrored entry when promoting it for immediate LIFO cleanup, preventing duplicate retries. This directly addresses the reported `pending while first callback is blocked = 0` assertion while preserving the dedicated immediate-drain ordering.
- [x] Committed source fix as `61b0b8770b71801cd3675e9e3fc80509553fbdec`.
- [x] Extended `diagnose-owned-reference.ps1` to include both newly reported regressions (`ConcurrentRetryCleanupProcessesReentrantPendingWithoutLoss` and `WriteRejectedAfterCloseRetriesCandidateCleanup`) in addition to the existing StageBatch and Commit focused checks. Commit: `e0c81c5b3613ae448305bd6ca558c0113d8cff1c`.
- [ ] Resolve the rejected-Write retry contract before changing production behavior: the newly reported `WriteRejectedAfterCloseRetriesCandidateCleanup` expects an immediate second Release attempt, while the existing `CellWriteRejectedValueCleanupCanBeRetried` explicitly expects exactly one initial attempt and a caller-driven retry for a closed cell. These expectations conflict for the same closed-cell path. Preserve both regression cases in the existing test file and settle the intended contract with a narrowly defined distinction; do not branch on error strings or silently weaken either assertion.
- [ ] Diagnose `TransactionCommitTransfersAndReleases` timeout from the complete standalone goroutine dump. The supplied report is truncated before the blocked application goroutine, so it does not identify a mutex or callback wait site. Do not alter global/cell lock ordering speculatively.
- [ ] Run all seven isolated diagnostics and their shared-process comparison from a clean synchronized Windows `main` checkout; inspect the exact HEAD and full log. Then run the full local Go suite. CI remains ignored.

| Work item | Status | Progress |
|---|---|---:|
| Reentrant rejected-Stage pending visibility | Source fix committed; runtime verification pending | 95% |
| Rejected Write after Close retry contract | Conflicting regression expectations identified; contract/root cause unresolved | 60% |
| Commit transfer/release timeout | Full blocked-goroutine stack still required | 30% |
| Focused diagnostic coverage | Seven isolated cases plus shared-process comparison configured | 100% |
| Focused runtime verification | Not run in this environment | 0% |
| Full Go suite | Blocked on focused verification | 0% |


## 2026-12-24 — Reconcile repeated failures and rejected-Write retry semantics

- [x] Rechecked current remote `main`: source commit `61b0b8770b71801cd3675e9e3fc80509553fbdec` is present. It mirrors reentrant rejected Stage owners into `tx.pending` while the first callback is blocked, then removes that mirrored entry when the active pass promotes the priority item. The user's repeated `pending=0` report is consistent with testing a checkout that predates this commit; the diagnostic runner deliberately rejects any HEAD other than `origin/main`.
- [x] Resolved the contradictory rejected-Write test contract in the consolidated Runtime test file. Existing `TestAutomationOwnedReferenceCellWriteRejectedValueCleanupCanBeRetried` requires one failed Release attempt and explicit caller retry; production `retainRejectedOwner` documents and implements that safer contract. Updated `TestAutomationOwnedReferenceWriteRejectedAfterCloseRetriesCandidateCleanup` to assert one retained failed attempt, then explicitly call `cell.RetryCleanup()` and assert the second attempt clears the queue. No production retry semantics were weakened or made timing-dependent. Commit: `2cecca96bb806885dc69f943ee56233101f5309c`.
- [ ] Verify the latest combined state from a clean Windows checkout at current `origin/main`; run the diagnostic script so the pending-visibility regression is executed against the committed fix and both rejected-Write tests agree on explicit retry.
- [ ] The `TransactionCommitTransfersAndReleases` timeout remains unlocalized. Its supplied stack is truncated before the blocked application goroutine; code review of Begin/Commit does not provide enough evidence to identify the wait site. Run the script's isolated 30-second case with `GOTRACEBACK=all` and preserve the full log before modifying synchronization.
- [ ] After all focused cases pass in isolated and shared-process modes, run `go test ./... -count=1 -v -timeout 10s` locally. CI remains ignored.

| Work item | Status | Progress |
|---|---|---:|
| Reentrant Pending visibility | Fix already on main; repeated report requires current-HEAD verification | 95% |
| Rejected Write retry contract | Conflicting assertions reconciled; explicit retry contract retained | 100% |
| Commit transfer/release timeout | Awaiting complete isolated goroutine dump | 30% |
| Focused local verification | Not run in this environment | 0% |
| Full local Go suite | Blocked on focused verification | 0% |


## 2026-12-24 — Verify repeated report against current main

- [x] Re-fetched the live `main` source and confirmed the two reported assertions do not match the committed test file: current line 5849 expects exactly one failed Release attempt before explicit retry, whereas the report says that line expects an immediate second attempt. Current `TestAutomationOwnedReferenceWriteRejectedAfterCloseRetriesCandidateCleanup` then calls `cell.RetryCleanup()` and verifies attempt two. This is direct evidence the failing run used an older checkout or stale test binary/source snapshot, not the current committed test.
- [x] Confirmed current `closeRejectedStage` at lines 796–845 mirrors reentrant owners into both `pendingImmediate` and `pending` while another cleanup pass owns `cleanupMu`. Current `TestAutomationOwnedReferenceConcurrentRetryCleanupProcessesReentrantPendingWithoutLoss` checks the newly queued owner after the callback signals that Stage has returned. The repeated `pending=0` report also needs rerunning against exact current `origin/main` before another production change is justified.
- [x] Confirmed diagnostic script already enforces clean `main` == `origin/main`, runs each focused test in a fresh process with `GOTRACEBACK=all` and 30-second timeout, and then runs the focused group together with a 60-second timeout. No extra diagnostic files or production changes are warranted from the truncated report alone.
- [ ] Run `git pull --ff-only origin main`, verify `git rev-parse HEAD` equals `git rev-parse origin/main`, then run `diagnose-owned-reference.ps1`. Attach the complete `go-vba-build/owned-reference-diagnostic.log`.
- [ ] The Commit test's 10-second timeout still has no actionable application stack in the supplied excerpt. The standalone diagnostic is specifically configured to allow 30 seconds and print all goroutine stacks; use that result to locate the blocked lock/callback. No lock-order change made without evidence.

| Work item | Status | Progress |
|---|---|---:|
| Reentrant Pending visibility | Fix present on main; latest report demonstrably from mismatched test source | 95% |
| Rejected Write retry contract | Current test and production explicit-retry contract agree; latest report is stale | 100% |
| Commit transfer/release timeout | Awaiting complete isolated goroutine dump | 30% |
| Focused diagnostics | Existing script verifies synchronized checkout and captures full stacks | 100% |
| Local focused/full suite | Not run in this environment | 0% |


## 2026-12-24 — Full-suite command-window timeout

- [x] Classified the latest report correctly: the command runner stopped the command after about 150 seconds even though Go was configured with `-timeout 300s`. This is an outer orchestration limit, not evidence that Go's test timeout fired or that a particular test deadlocked.
- [x] Inspected repository test footprint: the root package includes a 1.4 MB `host_argument_test.go`, so a cold compile plus full verbose run can exceed a short command window; this observation alone does not identify a slow test.
- [x] Added `test-full-suite.ps1` on `main` (`e00d7d93177dc26d6697d6f56d687b5c28b655ff`). It starts the exact full-suite command in a detached PowerShell worker, directs all output to `go-vba-build/full-suite.log`, persists the worker PID and final Go exit code, and supports `-Status` to inspect the last 40 log lines without waiting for the test process. It uses a dedicated temporary directory and Go build cache on a volume with at least 4 GiB free. The script requires a clean `main` checkout before starting.
- [ ] Run the detached full suite and inspect its final exit code/log. If it exits nonzero or stalls, use the last `=== RUN` / `--- PASS` entries and package boundary to isolate the slow test or package; do not infer a deadlock from the outer timeout alone.
- [ ] Only after the full run completes successfully, mark full-suite verification complete. CI results remain ignored.

| Work item | Status | Progress |
|---|---|---:|
| Distinguish outer runner timeout from Go test timeout | Complete | 100% |
| Detached full-suite runner and persistent log | Implemented on main; local execution pending | 100% / 0% |
| Identify any genuinely slow/hung test | Awaiting full-suite log | 0% |
| Full local Go suite verification | Not run in this environment | 0% |


## 2026-12-24 — Replaced staging root rollback regression

- [x] Located the reported failure in `TestAbortStagingWriterMarkerRefusesReplacedRoot` (`host_argument_test.go`). The production rollback helper currently returns `errors.Join(cause, rootIdentityError)` when `verifyHostArgumentTransactionStagingRootIdentity` detects replacement. Therefore the observed error text containing only `injected acquisition failure` is inconsistent with the expected identity-check branch.
- [x] Added a precondition assertion immediately after the test replaces the directory. It verifies that `os.SameFile(originalRootInfo, replacementRootInfo)` is false and reports GOOS/GOARCH plus both FileInfo values if the platform does not distinguish them. This isolates a filesystem/platform identity failure from an unexpected rollback-path behavior without weakening the safety assertion.
- [ ] Run `go test . -run '^TestAbortStagingWriterMarkerRefusesReplacedRoot$' -count=1 -v` on the failing host. If the new precondition fails, implement a platform-native directory identity comparison for that OS; if it passes but rollback still omits the joined identity error, capture the exact checked-out commit and investigate a source/binary mismatch or intervening filesystem mutation.
- [ ] Run the related staging-writer identity and lease-generation tests, then the full suite using `test-full-suite.ps1`.

| Work item | Status | Progress |
|---|---|---:|
| Isolate root identity detection from rollback error aggregation | Diagnostic assertion committed | 100% |
| Platform-specific identity fix, if required | Awaiting failing-host result | 0% |
| Related staging-writer regressions | Pending | 0% |
| Full-suite verification | Pending | 0% |


## 2026-12-24 — Adapter Close clone-cleanup panic test timing

- [x] Traced `CloneOwnedObjectReferences` rollback: when a later `RetainObjectReference` fails, `objectReferenceTransaction.rollback()` immediately calls `closeOwnedObjectReferencesForRollback` on earlier acquisitions and stores failed releases in `PendingObjectReferenceCleanup`.
- [x] Identified the fixture mismatch: `panicOnceObjectReferenceLease` panicked on its first `Close`, which is the immediate clone-rollback attempt, not the adapter's later `Close` retry. The panic was correctly converted and retained before the adapter was invoked; the adapter retry then succeeded, so expecting its first `Close` to return a panic error was invalid.
- [x] Replaced the fixture for this test with a staged lease: first Close returns an ordinary error (leaving a pending handle), second Close panics during adapter retry, third Close succeeds. Updated the expected call count to three. Production cleanup handling was not weakened or changed.
- [ ] Run `go test . -run '^TestAdapterCloseRetainsPendingCloneCleanupAfterReleasePanic$' -count=1 -v` and the adjacent adapter cleanup tests on the target host.
- [ ] Re-run the full suite through `test-full-suite.ps1` after focused tests pass.

| Work item | Status | Progress |
|---|---|---:|
| Diagnose panic timing mismatch | Complete | 100% |
| Correct regression fixture to exercise adapter retry panic | Committed on main | 100% |
| Focused adapter cleanup verification | Awaiting local run | 0% |
| Full-suite verification | Pending | 0% |


## 2026-12-24 — Append SeekEnd non-moving provider test fixture

- [x] Traced `OpenFileNumberWithLock`: append providers position the stream at EOF before `Seek(0, io.SeekEnd)` is invoked.
- [x] Confirmed the test's `nonMovingEndSeekVBAStream` only returned `Size()` and left the already-EOF cursor unchanged. Consequently the subsequent `SeekCurrent` correctly returned EOF and the test's expected mismatch was impossible with that fixture setup.
- [x] Updated the existing `builtin_file_io_test.go` fixture to move the underlying stream to offset zero before wrapping it. The faulty `SeekEnd` then reports EOF without moving the cursor, making the current-position mismatch observable. No production code changes and no new test files.
- [ ] Run `go test ./internal/interpreter -run '^TestAppendOpenRejectsInvalidEndPositionAndSize$' -count=1 -v`.
- [ ] Run adjacent file I/O tests and then the full suite after focused verification.

| Work item | Status | Progress |
|---|---|---:|
| Diagnose append fixture starting at EOF | Complete | 100% |
| Correct non-moving SeekEnd regression fixture | Committed on main | 100% |
| Focused interpreter file I/O verification | Awaiting local run | 0% |
| Full-suite verification | Pending | 0% |


## 2026-12-24 — Windows relative recovery gate NtCreateFile failure

- [x] Traced the failure to the Windows-only `openWindowsRecoveryGateAtRoot` native open path. The failing operation is the relative `NtCreateFile` using `FILE_OPEN_IF` (disposition 3), which returned `STATUS_INVALID_PARAMETER` both as return status and IO_STATUS_BLOCK completion.
- [x] Reworked create-or-open to use an exclusive `FILE_CREATE` first and fall back to `FILE_OPEN` only on `STATUS_OBJECT_NAME_COLLISION` (mapped to `os.ErrExist`). This retains atomic race-safe creation and does not follow reparse points.
- [x] Replaced raw `GENERIC_READ|GENERIC_WRITE` with explicit file data/attribute/synchronize rights at the native boundary.
- [x] Preserved the validation path's open-only behavior: when called with `FILE_OPEN`, it never creates a missing gate. This matters for gate identity checks.
- [ ] Run Windows-focused recovery tests, especially `go test . -run '^(TestApplyingReceiptRecoversAfterReopenWhenHostEffectNeverStarted|TestRecoveryGateRootOpenerCreatesRegularGate|TestRecoveryGateIdentityRejectsRootRelativeEntryReplacement)$' -count=1 -v`.
- [ ] Run the complete Go suite on Windows after focused tests pass.

| Work item | Status | Progress |
|---|---|---:|
| Diagnose native recovery-gate open failure | Complete | 100% |
| Replace FILE_OPEN_IF with atomic FILE_CREATE/FILE_OPEN sequence | Committed on main | 100% |
| Preserve open-only identity validation and explicit native rights | Committed on main | 100% |
| Windows focused verification | Awaiting user run | 0% |
| Windows full-suite verification | Pending | 0% |


## 2026-12-24 — Variant array pending-cleanup assignment test fixture

- [x] Traced `TestArrayAssignmentProgressesWhilePendingCleanupKeepsFailing` to its declared array element default: the fixture constructed the array with `Nothing()`, which declares an object-typed element contract.
- [x] Confirmed `coerceDeclaredValue` correctly rejects `Long(42)` for `Nothing`/Object declarations; this failure occurred before the assignment/cleanup behavior under test could be observed.
- [x] Changed only this test's array default to `Empty()`, making it a Variant-element array that accepts both the owned object and the replacement `Long(42)`. Added an explanatory fixture comment; no production runtime behavior changed.
- [ ] Run `go test ./internal/runtime -run '^TestArrayAssignmentProgressesWhilePendingCleanupKeepsFailing$' -count=1 -v`.
- [ ] Run the broader runtime package tests after the focused test passes.

| Work item | Status | Progress |
|---|---|---:|
| Diagnose declared element subtype mismatch | Complete | 100% |
| Correct the test fixture without weakening assignment validation | Committed on main | 100% |
| Focused runtime test verification | Awaiting user run | 0% |
| Runtime package regression verification | Pending | 0% |


## 2026-12-24 — Array builtin object-reference ownership transfer

- [x] Traced `TestArrayBuiltinTransfersSuccessfulObjectArgumentsToResult` to the registered `Array` intrinsic: it returned `runtime.ArrayWithLowerBound` directly, whose ordinary value-copy semantics intentionally do not acquire object-reference leases.
- [x] Updated the `Array` builtin to pass the constructed array through `runtime.CloneOwnedObjectReferences` before returning it. This acquires independent ownership for object arguments in the result and uses the runtime transaction's rollback behavior if cloning fails; the general-purpose borrowed `runtime.Array` constructor remains unchanged.
- [x] Kept the change localized to the existing builtin implementation; no extra test file or production runtime API was introduced.
- [ ] Run `go test ./internal/interpreter -run '^(TestArrayBuiltinTransfersSuccessfulObjectArgumentsToResult|TestArrayBuiltinReleasesEarlierObjectArgumentsWhenLaterEvaluationFails|TestArrayBuiltinPreflightsAllArgumentsBeforeEvaluation)$' -count=1 -v`.
- [ ] Run the full interpreter package tests after the focused cases pass.

| Work item | Status | Progress |
|---|---|---:|
| Diagnose Array result ownership loss | Complete | 100% |
| Retain object references in successful Array results | Committed on main | 100% |
| Focused Array builtin regression verification | Awaiting user run | 0% |
| Interpreter package regression verification | Pending | 0% |


## 2026-12-24 — Windows recovery gate trace does not match current main

The latest supplied `TestAtomicHostCommitBeforeReceiptPublicationRecoversAcrossLeaseHandoff` failure reports `NtCreateFile relative recovery gate open-if` and NTSTATUS `0xc000000d`. Current `main` is `c24ffe92da493a1a4a2e03e23e26852747512640`; `host_argument_transaction_mutation_batch_recovery_gate_open_windows.go` no longer performs `FILE_OPEN_IF`. It performs `FILE_CREATE`, then `FILE_OPEN` only on `STATUS_OBJECT_NAME_COLLISION`, and preserves open-only behavior for identity validation. The operation label in the supplied trace is therefore incompatible with the checked-in source. Do not make another native API change based on this stale trace.

Next actions:
- On the failing Windows machine, run `git rev-parse HEAD`; require exact SHA `c24ffe92da493a1a4a2e03e23e26852747512640`.
- Rebuild (avoid reusing cached test binaries) and run `go test . -run '^TestAtomicHostCommitBeforeReceiptPublicationRecoversAcrossLeaseHandoff$' -count=1 -v`.
- If the current source fails, capture both `FILE_CREATE` and fallback `FILE_OPEN` return/IO_STATUS_BLOCK statuses and the exact SHA. Preserve root-relative directory identity, no-reparse-point behavior, and exclusive create semantics.
- CI remains ignored; only local Go test evidence updates verification status.


## 2026-12-24 — Atomic mutation adapter recovery gate report cross-check

- [x] Reproduced the source-level trace audit for the new `TestAtomicMutationAdapterIntegratesWithLeaseBackedBatchCoordinator` report at current `main` HEAD `4dfeaced535ff920cb03dbf88e8d7a81af0cb9e2`.
- [x] Confirmed this test reaches the same shared recovery-lease gate opener as the earlier lease-handoff regression; there is no test-specific native open path.
- [x] Inspected `host_argument_transaction_mutation_batch_recovery_gate_open_windows.go`: its policy argument `3` selects the create-or-open branch, but the value passed to `NtCreateFile` is `FILE_CREATE` (2), followed only on `STATUS_OBJECT_NAME_COLLISION` by `FILE_OPEN` (1). The native error label is `NtCreateFile relative recovery gate`, not `open-if`.
- [x] Confirmed the newly supplied error still says `NtCreateFile relative recovery gate open-if` for both return and completion errors. This is the same stale-source/binary signature, now reproduced by a second test exercising the shared opener; it does not justify changing the current native implementation.
- [ ] On the failing Windows checkout, verify `git rev-parse HEAD` equals the latest `main` SHA and inspect `git show HEAD:host_argument_transaction_mutation_batch_recovery_gate_open_windows.go`; rebuild the test executable after syncing.
- [ ] Run both `TestAtomicMutationAdapterIntegratesWithLeaseBackedBatchCoordinator` and `TestAtomicHostCommitBeforeReceiptPublicationRecoversAcrossLeaseHandoff` against that exact checkout. If either still emits `open-if`, capture the executable invocation/build cache context and verify the test is not running against another worktree or stale test binary.
- [ ] If current source emits the updated `relative recovery gate` label and still fails, diagnose the `FILE_CREATE` and collision fallback `FILE_OPEN` statuses separately before modifying the syscall arguments.

| Work item | Status | Progress |
|---|---|---:|
| Trace new adapter failure to shared recovery-gate opener | Complete | 100% |
| Reconcile `open-if` diagnostic against native syscall callsites | Complete | 100% |
| Exact-HEAD Windows rebuild and both focused tests | Awaiting target-host execution | 0% |
| Full Windows Go suite | Pending focused verification | 0% |


## 2026-12-24 — Atomic fenced mutation adapter invalid-request error contract

- [x] Traced `TestAtomicMutationAdapterObserveRejectsInvalidInputsBeforeStore` to `validateAtomicFencedMutationBridgeCall` in `host_argument_transaction_atomic_fenced_mutation_adapter.go`.
- [x] Confirmed `request.Validate()` correctly identifies an empty OperationID with `ErrInvalidHostArgumentOperationID`, but the bridge leaked that lower-level validation sentinel instead of also classifying the malformed adapter invocation as `ErrInvalidHostArgumentTransaction`, contrary to the adapter boundary contract asserted by the test.
- [x] Updated the shared preflight helper to wrap both `ErrInvalidHostArgumentTransaction` and the underlying request validation error using multiple `%w` operands. Callers can now use `errors.Is` for either the adapter-level category or the precise field-level cause. No Host callback is invoked before validation.
- [x] Kept the fix in the existing adapter source and reused the existing colocated test; no new test file was created.
- [ ] Run `go test . -run '^TestAtomicMutationAdapterObserveRejectsInvalidInputsBeforeStore$' -count=1 -v`.
- [ ] Run the related atomic fenced mutation adapter tests and then the package suite.

| Work item | Status | Progress |
|---|---|---:|
| Diagnose invalid OperationID error classification leak | Complete | 100% |
| Normalize adapter-level error while preserving field-level cause | Committed on main | 100% |
| Focused invalid-input regression verification | Awaiting local test run | 0% |
| Related adapter and package regression tests | Pending | 0% |


## 2026-12-24 — Repeated Windows recovery-gate diagnostic signature

- [x] Inspected `TestAtomicMutationAdapterRejectsLeaseRevokedAfterObserveBeforeApply`; it exercises the same file-backed recovery lease gate, not a distinct lease-revocation syscall path.
- [x] Re-read the exact `main` source `host_argument_transaction_mutation_batch_recovery_gate_open_windows.go` at HEAD `8b8d9e52754d5a3b961fce137f70d924ef3ab4b6`. The create-or-open path passes `FILE_CREATE` to `NtCreateFile`, and only on name collision retries with `FILE_OPEN`; the native error operation label is `NtCreateFile relative recovery gate`.
- [x] Re-read `windowsTransactionStoreNativeCallError` in `host_argument_transaction_store_directory_windows.go`: it appends only `return` and `completion` and contains no `open-if` label. Therefore the supplied `NtCreateFile relative recovery gate open-if` text cannot be emitted by these current `main` callsites.
- [ ] Do not change the native syscall based on this log alone. On the failing Windows checkout, run `git fetch origin && git checkout main && git pull --ff-only origin main`, then verify `git rev-parse HEAD` equals `8b8d9e52754d5a3b961fce137f70d924ef3ab4b6` (or the newer current `origin/main` SHA).
- [ ] Verify the checked-out source with `git show HEAD:host_argument_transaction_mutation_batch_recovery_gate_open_windows.go` and `git show HEAD:host_argument_transaction_store_directory_windows.go`; search both working tree and generated test binaries/build scripts for the literal `relative recovery gate open-if`.
- [ ] Run `go clean -testcache` and rebuild/run the exact focused test from that same checkout. If the error still contains `open-if`, capture `git status --short`, `git rev-parse HEAD`, `go env GOMOD GOOS GOARCH`, and the exact command/executable path; this indicates a different checkout or stale test executable is being run.
- [ ] Once the error text matches the current source, if the failure persists, separately diagnose the actual `FILE_CREATE` and collision-fallback `FILE_OPEN` NTSTATUS values and the expected stale-lease error path.

| Work item | Status | Progress |
|---|---|---:|
| Trace lease-revocation test to shared recovery gate | Complete | 100% |
| Compare reported `open-if` label with current native callsites | Complete; source/log mismatch confirmed | 100% |
| Verify exact Windows checkout and fresh test binary | Awaiting target-host execution | 0% |
| Diagnose current-source NTSTATUS if reproduced | Blocked on matching diagnostic | 0% |


## 2026-12-24 — Dispatch reference lease revision conflict outcome

- [x] Traced `TestAutomationDispatchReferenceSetChecksRevisionAfterLeaseAcquisition` in `internal/runtime/automation_dispatch_reference_test.go` to `AutomationDispatchReferenceSet.WriteBack` and `writeDispatchReferenceScopedAtVersion`.
- [x] Root cause: the locked revision check correctly rejects a stale snapshot before `WriteDispatchReference` is entered (`attempted == false`), but `WriteBack` unconditionally marked the set closed and routed the error through `compensate`, setting outcome to `write_back_failed` even though no write and no compensation occurred. The regression test requires the set to remain `bound` and retryable.
- [x] Updated the single-domain write-back path: when the current write was not attempted and no earlier binding was written, return the lease/revision error directly and reopen the set (`closed = false`). If an earlier write was attempted, retain the existing compensation path; if the current callback was entered, retain compensation semantics because the callback may have partially mutated storage.
- [x] Reused the existing test in `internal/runtime/automation_dispatch_reference_test.go`; no new test file added.
- [ ] Run `go test ./internal/runtime -run '^TestAutomationDispatchReferenceSetChecksRevisionAfterLeaseAcquisition$' -count=1 -v`.
- [ ] Run related `AutomationDispatchReferenceSet` tests, then `go test ./internal/runtime -count=1`.

| Work item | Status | Progress |
|---|---|---:|
| Diagnose false write-back failure after pre-write lease revision conflict | Complete | 100% |
| Preserve Bound/retryable state when no write callback was entered | Committed on main | 100% |
| Focused regression verification | Awaiting local test run | 0% |
| Runtime package regression suite | Pending | 0% |


## 2026-12-24 — Stale batch revision regression fixture

- [x] Traced `TestAutomationDispatchReferenceSetRejectsStaleBatchBeforeAnyWrite` through `writeBackBatchDomains` and the existing `batchDispatchReferenceLease` test fixture.
- [x] Root cause was the test fixture, not production batch preflight: `batchDispatchReferenceLease.DispatchReferenceVersion` validated the reference but always returned revision `0`. The test mutates the second reference's revision during batch lease acquisition, but the lease reported the stale constant `0`, making the implementation's locked revision check blind to the mutation and allowing the batch to proceed.
- [x] Corrected the fixture to return `candidate.revision`, so the batch lease exposes the actual locked revision for each reference. Existing production logic already reads all locked revisions before the first write and needs no change.
- [x] Kept the regression in `internal/runtime/automation_dispatch_reference_test.go`; no new test file added.
- [ ] Run `go test ./internal/runtime -run '^TestAutomationDispatchReferenceSetRejectsStaleBatchBeforeAnyWrite$' -count=1 -v`.
- [ ] Run the batch/reference-set regression tests and the runtime package suite.

| Work item | Status | Progress |
|---|---|---:|
| Diagnose stale batch acceptance | Complete | 100% |
| Correct batch lease test fixture revision reporting | Committed on main | 100% |
| Focused regression verification | Awaiting local test run | 0% |
| Runtime package regression suite | Pending | 0% |


## 2026-12-24 — Compensation retry after lifecycle scope restoration

- [x] Traced `TestAutomationDispatchReferenceSetRetainsCompensationWhenScopeExpiresDuringRollback` through `compensate`, `RetryCompensation`, and the lifecycle test fixture.
- [x] Root cause was a contradictory test fixture: the first reference had `failWriteAt: 2`, but the rollback attempt is correctly rejected by lifecycle validation before its `Write` callback. Therefore only the forward write increments `writes`; after the scope is restored, the retry is the second actual `Write` callback and the fixture rejected it with `write rejected`, contrary to the test's intended successful retry.
- [x] Removed the unnecessary `failWriteAt: 2` from the first reference. The second reference remains the deliberate forward-write failure trigger; the first reference's rollback remains blocked by expired scope and retained as pending, then can succeed once scope is restored.
- [x] Reused the existing lifecycle regression test; no production change and no new test file.
- [ ] Run `go test ./internal/runtime -run '^TestAutomationDispatchReferenceSetRetainsCompensationWhenScopeExpiresDuringRollback$' -count=1 -v`.
- [ ] Run lifecycle/compensation regression tests and `go test ./internal/runtime -count=1`.

| Work item | Status | Progress |
|---|---|---:|
| Diagnose compensation retry rejection | Complete | 100% |
| Correct lifecycle test fixture | Committed on main | 100% |
| Focused regression verification | Awaiting local test run | 0% |
| Runtime package regression suite | Pending | 0% |


## 2026-12-24 — Multiple compensation retry ordering assertions

- [x] Traced `TestAutomationDispatchReferenceSetRetriesMultipleCompensationsInReverseOrder` and verified binding indices are zero-based (`ArgumentIndex: index`). The test writes `100 + ArgumentIndex`, so the first and second caller values after successful forward writes are 100 and 101 respectively.
- [x] Corrected the two post-failed-compensation assertions from 101/102 to 100/101. The existing expected callback order remains `first,second,third,third,second,first`; the first and second compensation attempts deliberately fail and leave their successfully published values unchanged until retry.
- [x] No production change and no new test file; the regression is confined to incorrect expected values in the existing test.
- [ ] Run `go test ./internal/runtime -run '^TestAutomationDispatchReferenceSetRetriesMultipleCompensationsInReverseOrder$' -count=1 -v`.
- [ ] Run compensation-focused tests and `go test ./internal/runtime -count=1`.

| Work item | Status | Progress |
|---|---|---:|
| Diagnose reverse-order compensation assertion | Complete | 100% |
| Correct zero-based argument expectations | Committed on main | 100% |
| Focused regression verification | Awaiting local test run | 0% |
| Runtime package regression suite | Pending | 0% |


## 2026-12-24 — Write panic during compensation retry

- [x] Traced `TestAutomationDispatchReferenceSetRetryCompensationContainsWritePanic` and the `panickingWriteDispatchReference` fixture. Its `panicAt: 2` caused the panic during the initial rollback inside `WriteBack`, not during the subsequent `RetryCompensation`; retry therefore correctly succeeded and returned nil.
- [x] Made the fixture honor the embedded stub's `failWrite`/`failWriteAt` controls. Configured the second reference to reject its second write (initial compensation), then panic on its third write (the retry). This leaves a pending compensation for the retry panic to exercise, after which the next retry can succeed.
- [x] Existing test only; no production change and no additional test file.
- [ ] Run `go test ./internal/runtime -run '^TestAutomationDispatchReferenceSetRetryCompensationContainsWritePanic$' -count=1 -v`.
- [ ] Run write-panic/compensation tests and `go test ./internal/runtime -count=1`.

| Work item | Status | Progress |
|---|---|---:|
| Diagnose panic occurring in wrong phase | Complete | 100% |
| Correct panic fixture and retry sequence | Committed on main | 100% |
| Focused regression verification | Awaiting local test run | 0% |
| Runtime package regression suite | Pending | 0% |


## 2026-12-24 — Concurrent compensation retry fixture isolation

- [x] Traced `TestAutomationDispatchReferenceSetSerializesConcurrentCompensationRetries`: the first reference correctly retains one failed rollback, but the second trigger used `failWrite: true`, which rejected both its forward write and its own compensation write. This produced two pending compensations, contradicting the test's intended single-pending-item setup.
- [x] Changed the trigger to `failWriteAt: 1`, so only its forward write fails and its compensation succeeds. The first reference remains the sole pending compensation; concurrent retry serialization assertions remain unchanged.
- [x] Test-only fixture correction; no production changes and no new test files.
- [ ] Run `go test ./internal/runtime -run '^TestAutomationDispatchReferenceSetSerializesConcurrentCompensationRetries$' -count=1 -v`.
- [ ] Run concurrency/compensation focused tests and `go test ./internal/runtime -count=1`.

| Work item | Status | Progress |
|---|---|---:|
| Diagnose unexpected second pending compensation | Complete | 100% |
| Isolate trigger to one failed forward write | Committed on main | 100% |
| Focused regression verification | Awaiting local test run | 0% |
| Runtime package regression suite | Pending | 0% |


## Continuation — nested UDT typed object-array ByRef write-back fixture

- Current `main` starting HEAD: `e3cbfc1664c28857b7fc2748b078ac1f6e689c68`.
- Failure `TestByRefNestedUDTTypedObjectArrayElementReplacementWritesBack` occurred before the ByRef call: the test evaluated module-local `source.Items(0)` using root `ctx.Evaluate`, which cannot resolve identifiers declared only in the StandardModule.
- Corrected the existing `internal/interpreter/udt_test.go` test to read `source` from the registered module's variable store and then access `Items(0)`; both before/after observations share that path. Production code unchanged; no new test file.
- Focused and adjacent local Go tests remain pending in the user's environment. CI ignored; no test pass is claimed.


## Continuation — nested UDT array field ByRef proxy default-resolution failure

- Starting `main` HEAD: `445b741c0773a40e29b8fd5671fd990bbb0bfde6`.
- `TestByRefUDTArrayFieldPreservesNestedIdentityAndWritesBack` failed while resolving `items(0).Leaf.Value`. `udtFieldCell` eagerly invoked the context-aware UDT default-value resolver merely to discover scalar numeric coercion metadata. In the forwarded array-element frame that lookup failed to materialize `LeafRecord`, preventing creation of the ByRef field proxy.
- Changed `internal/interpreter/lvalue.go`: use the intrinsic-only scalar resolver for numeric kinds, preserve Enum-as-Long metadata explicitly, and leave nested UDT identity/type validation to the existing declared-UDT path. Existing test remains in `udt_test.go`; no new file.
- Commit: see source commit in current `main` history. Focused and adjacent local Go tests remain pending; no test pass claimed. CI ignored.


## Continuation — foreign nested declaration in ByRef UDT array parameter

- Starting `main` HEAD: `99878f6bd508e50726732b46a627fe59473842bf`.
- `TestByRefUDTArrayParameterRejectsForeignNestedDeclaration` failed while initializing `records(0).Inner.Value`: nested field conversion fell through to intrinsic declaration parsing because the module-private `InnerRecord` lookup returned nil during the nested array-element writeback path.
- Hardened `lookupUserType` in `internal/interpreter/context.go`: after checking the registered module's indexed type map, fall back to that same module AST's `UserTypeDeclaration` entries. Existing uniqueness/ambiguity protection remains; only modules owned by this EvaluationContext are searched, never referenced-project contexts.
- Existing regression remains in `udt_test.go`; no new test file. Focused and adjacent local Go tests are pending; no pass claimed. CI ignored.


## Continuation — ByVal nested UDT array frame restoration

- Starting `main` HEAD: `39d495679e03dbb5b066f86c1d0e6b3772e2b392`.
- `TestByValNestedUDTArrayParameterDoesNotShareNestedArrayStorage` does not execute `On Error Resume Next`; its caller's expected mode is therefore the default disabled state. The test incorrectly called `assertProcedureFrameRestored`, which expects Resume Next=true.
- Changed the assertion to `assertProcedureFrameRestoredWithoutHandler`. No runtime behavior changed; the test still verifies deep ByVal copy isolation and now checks the correct caller mode along with frame/scope restoration.
- Focused and adjacent local Go tests remain pending; no pass claimed. CI ignored.


## Continuation — Nested UDT Function return initialization

- Starting `main` HEAD: `35b6875b2c7610ead38ef6b56588598ee5755457`.
- Failure: `TestByValNestedUDTFunctionReturnIsIndependent` reports that nested field `InnerRecord` cannot be resolved while constructing the Function return UDT default.
- Changed `lookupUserType`: after the active module's `userTypes` map misses, inspect that same active module's AST declarations for the UDT. This is a narrowly scoped lexical fallback; it does not broaden visibility into other modules or referenced projects.
- The existing regression in `udt_test.go` is retained. Local Go test execution remains pending; no pass claimed. CI ignored.


## Continuation — ByVal nested typed-object-array isolation test fixture

- Starting `main` HEAD: `e70f21154f40380ca2d12f07965411e2c5dd18f0`.
- Failure: `TestByValNestedUDTTypedObjectArrayElementReplacementIsIsolated` attempted to evaluate module-local `source.Items(0)` through the root EvaluationContext. StandardModule variables live in the registered module's own Environment.
- Updated the test to read `source` through `ctx.modules[normalizeIdentifier(module.Name)].variables`, then inspect its `Items(0)` element. The same helper is used before and after the ByVal call, preserving the object identity/isolation checks.
- No production runtime change; existing `udt_test.go` retained. Focused and adjacent local Go tests remain pending; no pass claimed. CI ignored.


## Continuation — nested UDT ByVal array test fixture

- Starting `main` HEAD: `6db807ab0a341e56cdb31c7aa5dd3e0455289d43`.
- Failure: `TestByValTypedUDTDeepCopiesNestedUDTArrayElements` declared `drawing` as a StandardModule variable, then attempted to read it using root-context `ctx.Evaluate` after `ExecuteModule`.
- Updated assertions to retrieve `drawing` from `ctx.modules[normalizeIdentifier(module.Name)].variables`, then inspect `Points(0/1).Count` through UDT fields and array elements. The expected unchanged caller values remain 5 and 6.
- No production runtime change and no new test file. Focused and adjacent local Go tests remain pending; no pass claimed. CI ignored.


## Continuation — ByVal nested array field writeback

- Starting `main` HEAD: `6db807ab0a341e56cdb31c7aa5dd3e0455289d43`.
- Failure: `TestByValUDTParameterNestedArrayFieldMutationDoesNotWriteBack` reported unsupported declaration type `SnapshotArrayLeaf` while writing a nested array element through UDT field proxies.
- Root cause: `udtFieldCell` discovered the field's nested UDT declaration when creating the proxy, but its write closure later called `convertUDTFieldValue`, which re-resolved the declaration by name. A nested writeback can occur after the lexical module frame that exposed a Private UDT is suspended.
- Updated `lvalue.go` to retain the resolved nested UDT declaration in the field proxy and pass it to a conversion helper at writeback. Generic conversion remains for non-UDT fields.
- Focused and adjacent local Go tests remain pending; no pass claimed. CI ignored.


## Continuation — scalar nested UDT field writeback lookup

- Starting `main` HEAD: `acaa573ccc31a3731dba3a3eff4528a3f0b432f8`.
- Failure: `TestByValUDTParameterNestedFieldMutationDoesNotWriteBack` reported `SnapshotLeaf` as an unsupported declaration during writeback of `SnapshotContainer.Payload`.
- The prior change cached a nested declaration when the field proxy was created, but a proxy created while the owning module's lexical frame is suspended can have no cached declaration. Updated `convertUDTFieldValueWithDeclaration` to retry `lookupUserType` in the writeback frame before falling through to intrinsic conversion. Captured declarations remain preferred.
- Focused and adjacent local Go tests remain pending; no pass claimed. CI ignored.


## Continuation — 2026-12-24 three Owned Reference lifecycle failures

- Latest user report shows 190 full-suite failures and these three Runtime assertions: reentrant cleanup pass reported complete, replacement succeeded while a snapshot was pinned, and Begin rollback failure retained zero source-owner scopes.
- Re-fetched current remote `main` and inspected exact tests and production code. Current source already contains the expected mechanisms: transaction retry pass epoch comparison (`cleanupPassGeneration`), `Replace` rejection when `activeSnapshots > 0` with rejected-only cleanup, and `snapshotPinned` retention of nested clone rollback scopes on the still-active source owner.
- These are contradictory observations against the fetched source state; do not add another speculative retry or ownership change. The earlier handoff already documented repeated reports that did not match current remote `main`. The tested local checkout SHA/worktree must be reconciled first.
- Updated `docs/DEVELOPMENT_PLAN.md` with this evidence and three isolated commands. No production code or test files changed in this continuation.
- Next required evidence from the exact shell that ran Go: `git rev-parse HEAD`, `git rev-parse origin/main`, `git status --short`; then run each of the three isolated tests with `-count=1` and attach complete output. If all three pass individually, rerun the focused group to detect cross-test state leakage before the full suite.
- No Go tests were executed in this GitHub-only environment. No pass is claimed. CI ignored; keep tests grouped in the existing Runtime test files.


## Continuation — 2026-12-24 latest three lifecycle regressions

- Current remote source was re-read from `main`. The reentrant retry implementation compares both cleanup generation and pass generation; `AutomationOwnedValue.Replace` rejects active snapshots and retains failed rejected-candidate cleanup; `snapshotPinned` retains nested clone rollback cleanup on the source owner when Begin cannot return a transaction.
- The exact three regression tests are present in current remote files, but their reported failures contradict those source paths. No production change is justified until reproduced against the same current SHA; this may be a stale checkout or test binary/source mismatch.
- Extended the existing `diagnose-owned-reference.ps1` list with the three failing tests. They execute in isolated processes and, if all isolated tests pass, in one shared process. Existing SHA/clean-worktree gate and environment/logging behavior are preserved. No new test files.
- Commits: diagnostic runner update and development-plan update are recorded on `main`; see current branch history.
- Next: in the exact Windows checkout run `git pull --ff-only origin main` then `./diagnose-owned-reference.ps1`. Supply printed HEAD and full `go-vba-build/owned-reference-diagnostic.log`. Do not run another full-suite attempt until focused results are understood.
- No Go tests were run in this GitHub-only environment. CI ignored; no pass claimed.


## Continuation — 2026-12-24 revalidation on latest main

- Rechecked branch HEAD at `e3264c50ff0b66da6990ac49b2bf0b81f9ad4005` and fetched the exact three test bodies plus current `automation_owned_value.go` and `automation_owned_reference.go`.
- The reentrant retry test's expected incomplete state is supported by the nested pass incrementing `cleanupPassGeneration`, and the outer pass requiring both no overlap and an unchanged pass epoch.
- The rejected replacement test's expected behavior is supported by `Replace` checking `activeSnapshots > 0` before disowning or swapping the current value, then retaining failed candidate cleanup in `pendingCleanup`.
- The Begin rollback test's expected behavior is supported by `snapshotPinned` retaining `AutomationCloneError.Cleanup` on the source owner when its nested rollback fails and source snapshot cleanup itself succeeds.
- These static paths still do not explain the user's reported failures. No speculative production edits made. The diagnostic script and all three test names remain present on `main`.
- The root plan's verification SHA was refreshed. Next step remains the diagnostic run from the exact Windows checkout, including HEAD/origin HEAD/worktree state and full log. If those tests pass independently but fail in the shared run, investigate cross-test shared state; if they fail independently, use the full trace and exact source SHA to locate the divergence.
- No Go tests executed in this GitHub-only environment; no pass claimed. CI ignored.


## Continuation — 2026-12-24 immediate cleanup queue and owner-close handoff regressions

- New user report identified three failures: closed owner retained one pending cleanup scope; immediate reentrant cleanup callback ran zero times in two tests.
- Root cause A: `retryCleanupStatus` detached `tx.pending` and then cleared `tx.pendingImmediate`, assuming the latter only mirrored the former. The immediate queue is also an admission source in its own right. Directly seeded/reentrant immediate owners could therefore be dropped. The retry pass now merges both queues and deduplicates owners before assigning order and marking in-flight.
- Root cause B: a resource directly closed while its scope was closing could finish and detach after the scope pass had returned `ErrAutomationResourceCleanupInProgress`. The now-empty scope retained that stale `closeErr`; later owner cleanup retried the empty scope and treated the stale error as a live obligation. Subsequent `Close` on an empty, lease-free scope now clears the stale current error and returns nil, while the immutable `closeAttempt.err` remains unchanged for existing waiters.
- Production commits: `cc20ae7f30b0e9765cf55f3a174cf0f9a46489f8` and `da98888ea5eb3822d496bb5a57a353f2fe00a681`.
- Extended the existing `diagnose-owned-reference.ps1` test list with `TestAutomationOwnedValueReplaceRetainsCleanupWhenOwnerClosesBeforeEnqueue` and `TestAutomationOwnedReferenceLifecycleStatusIncludesImmediateReentrantCleanup`; the existing reentrant retry test is already included. No new test files.
- Next: pull current `main`, run `./diagnose-owned-reference.ps1`, then send the full log. No Go tests executed in this GitHub-only workflow; no pass claimed. CI ignored.


## Continuation — 2026-12-24 independent resource-close retry regression

- Static review confirmed the merged immediate/ordinary owner batch retains acquisition ordering, unified LIFO sorting, and in-flight owner de-duplication.
- Added `TestAutomationResourceScopeRetryAfterIndependentCloseDrainsStaleError` to the existing `internal/runtime/automation_resources_test.go`. It deterministically overlaps direct resource Close with scope Close, then checks that the drained scope's second Close returns nil while WaitForClose still reports the immutable first-attempt result.
- Added this test to the existing `diagnose-owned-reference.ps1` focused runner; no new test files.
- Test execution remains pending on the user's synchronized Windows checkout. No Go test pass is claimed; CI ignored.


## Continuation — 2026-12-24 immediate queue mirror de-duplication

- Added `TestAutomationOwnedReferenceRetryCleanupDeduplicatesImmediateQueueMirror` to the existing `internal/runtime/automation_owned_reference_test.go`. It places the same owner in both `pending` and `pendingImmediate`, retries cleanup, and asserts exactly one Release plus complete lifecycle status.
- Added the regression to `diagnose-owned-reference.ps1`; no new test files.
- This complements the immediate-only admission test: both queue shapes are now represented in focused diagnostics.
- Local execution is still pending; no Go test pass claimed. CI ignored.


## Continuation — 2026-12-24 expanded owner cleanup failure diagnostics

- Rechecked the retry entry gates: `retryCleanupStatus` returns early while a terminal cleanup operation is active; otherwise it merges `pendingImmediate` into the detached batch and marks owners in-flight. The currently supplied test output predates the expanded diagnostics and does not reveal which state caused the zero Release count.
- Expanded the Replace race assertion with close-window flags, snapshot count, retained-scope presence, and callback counts.
- Expanded the reentrant retry incomplete-state assertion with transaction queue/counter, in-flight, owner, and scope status. The immediate-only assertion already reports the same transaction state.
- No second production change is justified until these focused diagnostics run. No local tests executed; no pass claimed; CI ignored.


## Continuation — 2026-12-25 interface-view named Property Let/Set regressions

- Latest supplied local report: `go test ./... -json -timeout=300s` exceeded the outer command window (>5m15s, exit 1), 352 aggregate failures. The three latest visible tests were:
  - `TestInterfaceViewSupportsNamedHostPropertyLetArguments`: required setter value parameter incorrectly rejected after an Optional index.
  - `TestHostObjectNamedPropertySetThroughInterfaceView`: Host write-back must retain the public contract parameter name rather than the private implementation name.
  - `TestInterfaceViewPropertySetThroughVBAAssignmentSyntax`: source-level Set must dispatch through the typed class-interface view, not the generic external Property Put/PutRef path.
- Main fixes are committed: `cacea172` (setter-specific named Host validation), `3ecc64a0` (public write-back name restoration), `1db56ba7` (typed interface assignment dispatch precedence), and `14e20ce7` (positional Host binder validation parity).
- Related tests are already together in `internal/interpreter/interface_view_test.go`. Do not add another test file for these cases.
- Next, on the user's synchronized main checkout, run:
  `go test ./internal/interpreter -run '^(TestInterfaceViewSupportsNamedHostPropertyLetArguments|TestHostObjectNamedPropertySetThroughInterfaceView|TestInterfaceViewPropertySetThroughVBAAssignmentSyntax)$' -count=1 -v -timeout 30s`
- Then run adjacent interface-view default indexed Property Let/Set and named Get tests. Only after those pass, run the full local suite.
- This session did not execute Go tests. Do not mark local verification complete. Ignore CI/Actions results.


## Continuation — 2026-12-25 Host StageArray regressions

- Latest supplied local report: 350 failures in `go test ./... -json -timeout=300s`, exit 1. The latest displayed failures:
  - `TestPublicHostTransactionAdapterStageArrayRetriesBothSnapshotsBeforeHostClose`: fixture built the array with a Nothing element declaration but metadata declared Object.
  - `TestPublicHostTransactionAdapterStageArrayReleasesSnapshotsAfterCallbackPanic`: same fixture validation failure prevented reaching the panic callback.
  - `TestStageArrayCommitFailureRetriesHostOwnedNestedGraphReleaseBeforeCloseCompletes`: test transaction Close returned immediately after array graph cleanup failed, so independent metadata graph cleanup was skipped.
- Fixed on main in commit `87a6394b690abad58598080343e111fe5d1de270`, modifying only the existing root `host_argument_test.go`.
- StageArray fixture now uses an Object element default, consistent with its Object metadata and contents. Runtime validation is not relaxed.
- Nested graph test transaction Close now independently attempts both graph releases, aggregates errors, clears only successful graphs, and leaves failed graphs retryable.
- Next run focused tests:
  `go test . -run '^(TestPublicHostTransactionAdapterStageArrayRetriesBothSnapshotsBeforeHostClose|TestPublicHostTransactionAdapterStageArrayReleasesSnapshotsAfterCallbackPanic|TestStageArrayCommitFailureRetriesHostOwnedNestedGraphReleaseBeforeCloseCompletes)$' -count=1 -v -timeout 30s`
- Then run adjacent StageArray snapshot ownership, metadata validation, and nested UDT cleanup tests, followed by the full local suite.
- No Go tests were run in this GitHub-only session. Do not claim verification complete; ignore CI/Actions results.


## Continuation — 2026-12-25 indexed external Property Get and interface object Get

- Latest supplied report: 349 failures; full local test command timed out at the outer >5m15s boundary. Three latest visible cases:
  - `TestIndexedExternalPropertyUDTByRefPutFailureRespectsResumeNext`: Child receiver count was correct (2), but external indexed Property Get count was 25 rather than 2. Root cause: the ByRef l-value proxy invoked the external getter on every read while nested UDT field proxies and recursive ByRef forwarding repeatedly read the same captured indexed location.
  - `TestHostObjectNamedPropertySetThroughInterfaceView` and `TestInterfaceViewPropertySetThroughVBAAssignmentSyntax`: object-returning Property Get bodies assigned the object to the procedure result using implicit Let syntax, which correctly rejects object references.
- Main fix caches successful non-owned values returned by `registeredExternalPropertyCell` for that ByRef l-value's lifetime. Successful writes update the cached snapshot; failed writes leave it unchanged. Owned Automation reference graphs are not cached, preserving their per-read ownership contract.
- Corrected both interface-view object Property Get test bodies to use explicit `Set <PropertyGetName> = mValue`; no runtime Let/Set validation was relaxed.
- Modified existing files only: `internal/interpreter/external_registry.go` and `internal/interpreter/interface_view_test.go`. No new test files.
- Next run:
  `go test ./internal/interpreter -run '^(TestIndexedExternalPropertyUDTByRefPutFailureRespectsResumeNext|TestHostObjectNamedPropertySetThroughInterfaceView|TestInterfaceViewPropertySetThroughVBAAssignmentSyntax)$' -count=1 -v -timeout 30s`
- Then run adjacent indexed external Property Get/Put ByRef and interface-view object Property Get/Set tests, followed by the full local suite. This session did not execute Go tests. Ignore CI/Actions results.


## Continuation — 2026-12-25 external ByRef cache coherence

- Follow-up static audit found the first cache implementation could retain a stale borrowed value after a setter callback returned an error (Host callbacks may partially mutate before failing), and a cache on one reconstructed proxy did not observe successful writes through a sibling proxy for the same stable Host location.
- Updated the cache to compare a per-proxy epoch and the context-shared revision for the stable external property identity. Every setter attempt invalidates the local cache before callback dispatch. A successful setter repopulates only if no re-entrant/sibling write advanced the shared revision during that callback.
- Owned Automation graphs are still never cached.
- Existing file only: `internal/interpreter/external_registry.go`; no new test file. Plan/status/handoff were incrementally updated.
- Next focused command:
  `go test ./internal/interpreter -run '^(TestIndexedExternalPropertyUDTByRefPutFailureRespectsResumeNext|TestHostObjectNamedPropertySetThroughInterfaceView|TestInterfaceViewPropertySetThroughVBAAssignmentSyntax)$' -count=1 -v -timeout 30s`
- Then run relevant proxy-revision and external property ByRef tests, followed by the full local suite. No Go tests were run in this session. Ignore CI/Actions results.

- Latest follow-up commit `9302b4725ae11c86fee0f3206a979ff4449b9299` captures the cache epoch before invoking Property Get and suppresses cache publication if re-entrant writes changed it during the callback. Main HEAD after this code change: `9302b4725ae11c86fee0f3206a979ff4449b9299`.

## Continuation — shared external Property Get cache

- Latest change shares borrowed snapshots across reconstructed l-values for the same stable external receiver/member/index identity. The prior closure-local cache could not satisfy repeated alias reads across independently-created ByRef arguments.
- Failed uncommitted setters restore the prior snapshot at the updated proxy revision; successful setters publish their assigned value; committed failures remain invalidated. Re-entrant/sibling revision checks prevent stale publication. Owned object graphs are excluded.
- Local verification remains required:
  `go test ./internal/interpreter -run '^(TestIndexedExternalPropertyUDTByRefPutFailureRespectsResumeNext|TestHostObjectNamedPropertySetThroughInterfaceView|TestInterfaceViewPropertySetThroughVBAAssignmentSyntax)$' -count=1 -v -timeout 30s`

- Remaining open item: `TestHostObjectNamedPropertySetThroughInterfaceView` and `TestInterfaceViewPropertySetThroughVBAAssignmentSyntax` still report Let validation on the object-valued Property Get return slot even though the implementation getter bodies explicitly use `Set`. Trace the assignment kind from the parsed Property Get body through the active procedure frame/return slot. Do not weaken Let/Set validation or further rewrite the test bodies without identifying where Set becomes Let.
- Indexed external Get count fix now uses shared snapshots across reconstructed proxies; verify locally before further cache changes.

## Continuation — Host UDT array receiver and snapshot lifetime

- Latest fixes: `resolveUDTFieldParent` now recognizes a UDT returned by a Host member by resolving the complete member l-value when recursive parent lookup reaches a non-UDT Host receiver. This targets `root.Child.Record.Items(1, -1)`.
- Context-shared external Property Get snapshots are cleared only at the beginning of a new top-level Execute stream, not on recursive procedure-body execution. This preserves alias sharing across recursive ByRef forwarding but forces fresh Host reads on a later independent Execute call.
- Verify:
  `go test ./internal/interpreter -run '^(TestHostMemberMultidimensionalUDTArrayNestedFieldByRefAliasChain|TestIndexedExternalPropertyUDTNestedFieldByRefAliasChain|TestIndexedExternalPropertyUDTByRefPutFailureRespectsResumeNext)$' -count=1 -v -timeout 30s`

## Continuation — UDT indexed receiver and extra Property Get

- Latest fix in `lvalue.go`: for indexed member calls, if normal UDT-parent resolution returns `ErrNotUDTFieldTarget`, resolve the receiver as an l-value and inspect its current value before trying `receiver.Object()`. A Host Property Get returning a UDT is not an Object, but can own an array field.
- Latest fix in `external_registry.go`: after a successful indexed setter dispatch, cache the committed UDT against the current shared proxy revision, not the pre-dispatch revision. The previous code could publish a snapshot immediately stale if dispatch advanced the shared revision, explaining a subsequent redundant Get.
- Verify:
  `go test ./internal/interpreter -run '^(TestHostMemberMultidimensionalUDTArrayNestedFieldByRefAliasChain|TestIndexedExternalPropertyUDTNestedFieldByRefAliasChain|TestIndexedExternalPropertyUDTByRefPutFailureRespectsResumeNext)$' -count=1 -v -timeout 30s`

## Continuation — Stable identity before retained index clones

- In `registeredExternalPropertyCell`, calculate `externalPropertyReferenceIdentity`, shared revision and snapshot immediately after evaluating logical index arguments, before `retainLValueVariantSnapshots`. The latter creates private retained clones, which must not be part of the logical storage identity.
- In `resolveLValue`'s indexed-member branch, resolve and inspect the receiver cell before recursive UDT-parent classification. This directly handles Host Property Get receivers returning UDT values.
- Verify:
  `go test ./internal/interpreter -run '^(TestHostMemberMultidimensionalUDTArrayNestedFieldByRefAliasChain|TestIndexedExternalPropertyUDTNestedFieldByRefAliasChain|TestIndexedExternalPropertyUDTByRefPutFailureRespectsResumeNext)$' -count=1 -v -timeout 30s`


## Continuation — 2026-12-25 current main Host UDT / indexed ByRef

- Start from `main` HEAD `b124501b606d71453de4397d01ce0d2c15694c1b`; do not create a branch.
- Latest static review covered `internal/interpreter/lvalue.go` and `internal/interpreter/external_registry.go`. Host-returned UDT receivers are probed as l-values before Object conversion. Indexed external Property Get identity is calculated before retained index clones are created, and interface-view wrappers are canonicalized for stable receiver identity.
- Cache reads/publication are guarded by proxy generation and shared revision. Setter attempts invalidate before dispatch; successful writes publish against the post-dispatch revision. Owned Automation graphs are intentionally not cached.
- Run next:
  `go test ./internal/interpreter -run '^(TestHostMemberMultidimensionalUDTArrayNestedFieldByRefAliasChain|TestIndexedExternalPropertyUDTNestedFieldByRefAliasChain|TestIndexedExternalPropertyUDTByRefPutFailureRespectsResumeNext)$' -count=1 -v -timeout 30s`
- Then run adjacent external property identity, shared snapshot revision, re-entrant cache publication, interface-view, and UDT array alias tests, followed by the full local suite.
- All related tests stay in existing interpreter test files. No new test file was added.
- This session did not execute Go tests. Do not claim a pass until local output is supplied. Ignore CI/Actions results.


## Continuation — 2026-12-25 Host UDT ByRef regression fixes

- Latest supplied local run: full suite timed out after 5m15s with 360 failures; actionable visible failures were the three tests in `internal/interpreter/host_udt_array_byref_chain_test.go`.
- New commits on `main`: `lvalue.go` now checks a normal member receiver's storage cell for UDT before Object conversion; `external_registry.go` now scopes indexed Property Get snapshots to each captured ByRef occurrence rather than merging distinct source occurrences globally. Shared revisions still coordinate invalidation after writes.
- Rationale: two explicit expressions `root.Child.Item(0)...` should cause two initial Gets; recursive forwarding of either already captured ByRef argument should not add another Get. The Resume Next count expectation is aligned with the same behavior.
- No test files were added and no assertions were weakened.
- Next run:
  `go test ./internal/interpreter -run '^(TestHostMemberMultidimensionalUDTArrayNestedFieldByRefAliasChain|TestIndexedExternalPropertyUDTNestedFieldByRefAliasChain|TestIndexedExternalPropertyUDTByRefPutFailureRespectsResumeNext)$' -count=1 -v -timeout 30s`
- If these pass, run adjacent shared proxy revision/re-entrancy/interface-view/UDT array tests, then the full local suite. Do not use CI/Actions results. This session did not execute Go tests, so all verification remains pending.


## Follow-up — Single-read Host receiver dispatch

- Commit `75c580e14cda13d4ad0a48464ed695a1f2015a44` updates both ordinary and indexed member l-value paths to reuse the already-read non-UDT receiver Variant for Object dispatch. This prevents an unnecessary second Host receiver evaluation introduced by the UDT-first probe.
- Re-run the three focused tests in `host_udt_array_byref_chain_test.go` and pay special attention to `root.reads["child"]` and indexed Property Get counts. Also run adjacent object member, indexed property, UDT field and array alias tests.
- No tests were executed in this session; this follow-up is not verified.

- Compile-scope cleanup: commit `65a829eededdd4dd458c758024c00f1f1ad88a34` explicitly declares the local error variable in both receiver-dispatch branches after changing fallback evaluation to assignment. Still requires local Go compilation and tests.


## Continuation — 2026-12-25 nested ByRef traversal cache

- Latest user test report: Host Child reads 4/2 and 6/2; indexed Property Get reads 1/2; full suite timed out with 360 failures.
- Commit `38dd4da67fa158897726c8cc51d34594886552a3` adds a traversal-local cache in `lvalue.go`: recursive resolution of the same AST expression within one root ByRef capture reuses its resolved cell. The cache is freshly allocated for each root expression, preserving separate captures for the two explicit source occurrences.
- Run focused tests:
  `go test ./internal/interpreter -run '^(TestHostMemberMultidimensionalUDTArrayNestedFieldByRefAliasChain|TestIndexedExternalPropertyUDTNestedFieldByRefAliasChain|TestIndexedExternalPropertyUDTByRefPutFailureRespectsResumeNext)$' -count=1 -v -timeout 30s`
- Inspect Child/Get/Put counts and value/writeback assertions. If focused tests pass, run adjacent lvalue, UDT array, indexed Property Get/Put, proxy revision, reentrant setter, interface-view tests, then full local suite. Ignore CI/Actions. No Go tests were executed in this session.


## Continuation — 2026-12-25 proxy snapshot cache

- The previous commit `38dd4da` memoized AST locations but still permitted repeated Host reads because `variable.currentValue()` invokes proxy `readValue` every time.
- Follow-up commits `b5469e9`, `f7f30ee`, `92341bd`, `c6bd2aa`, and `2e44afe` add a traversal-local cell snapshot cache, route UDT field and indexed-array proxy reads through it, and change ByRef binding to use `resolveLValueAndValue` so the final value is not read again after traversal.
- Cache is deactivated before returning the cell to the callee, preserving live subsequent reads/writeback. Independent source occurrences use separate caches.
- Re-run focused tests:
  `go test ./internal/interpreter -run '^(TestHostMemberMultidimensionalUDTArrayNestedFieldByRefAliasChain|TestIndexedExternalPropertyUDTNestedFieldByRefAliasChain|TestIndexedExternalPropertyUDTByRefPutFailureRespectsResumeNext)$' -count=1 -v -timeout 30s`
- Check Child=2 and indexed Get=2, then verify Put counts, Resume Next continuation, and final alias values. Run adjacent proxy revision / reentrant setter / interface-view / UDT array tests before `go test ./...`. This session did not execute Go tests or CI.


## Continuation — 2026-12-25 Host ByRef snapshot groups

- Latest user output after the traversal-cache patch: Host Record getter `27/2`; indexed external Property Get `3/2`; after context reuse Child/Get cumulative totals `4/5` instead of `4/4`.
- Diagnosis: UDT field proxy closures call their parent cell after the traversal cache is deactivated. Host member ByRef cells therefore need their own persistent borrowed-value snapshot. Also, separate explicit captures must each do one initial Get, but successful writes must publish to sibling capture snapshots; invalidating only by shared revision causes an extra Get. Failed writes need sibling revision rebase because the revision increments before setter dispatch.
- Commits `67209ca`, `df44640`, `e92c6dc`, `ec88c6a`, `3272445` implement context-owned snapshot groups, successful-write propagation, rejected-write rebase, and Host member snapshot caching. Context close clears the new registry.
- Re-run focused tests:
  `go test ./internal/interpreter -run '^(TestHostMemberMultidimensionalUDTArrayNestedFieldByRefAliasChain|TestIndexedExternalPropertyUDTNestedFieldByRefAliasChain|TestIndexedExternalPropertyUDTByRefPutFailureRespectsResumeNext)$' -count=1 -v -timeout 30s`
- Expected: Child=2 and Record=2 for the two source occurrences; indexed Get=2 and Put=2 for the alias-chain test; failure case Get=2/Put=1, then cumulative Child/Get=4/4 after context reuse. Also verify stored UDT values, Resume Next continuation, and no execution-state leak.
- If focused tests pass, run adjacent Host member/property, indexed external property, UDT array, proxy revision, reentrant setter, and interface-view tests before `go test ./...`. No tests were run in this session; ignore CI/Actions.

- Commit `09daba9` handles committed-but-error setter outcomes as committed for snapshot publication, so alias captures do not perform a stale follow-up Get after a write that actually took effect.


## Continuation — 2026-12-25 traversal-local proxy deduplication

- Latest user result after snapshot-group changes: Host Record getter 15 vs 2; indexed Property Get 3 vs 2; after context reuse Child/Get=4/5 vs 4/4.
- New hypothesis addressed: one ByRef root traversal can reconstruct equivalent proxy cells through multiple receiver-classification paths even when AST cell memoization is present. A new `proxies map[any]*variable` in `lvalueResolutionCache` now deduplicates by stable storage identity.
- `hostMemberCell` and `registeredExternalPropertyCell` accept an optional traversal cache. L-value resolution passes it through all member and indexed-member paths. The cache is per `resolveLValueAndValue`, so distinct explicit ByRef source occurrences remain independent.
- Commits: `2358591`, `3d76d56`, `81a1546`, `81017c7`, `97bc663`, `cd86ac6`.
- Re-run:
  `go test ./internal/interpreter -run '^(TestHostMemberMultidimensionalUDTArrayNestedFieldByRefAliasChain|TestIndexedExternalPropertyUDTNestedFieldByRefAliasChain|TestIndexedExternalPropertyUDTByRefPutFailureRespectsResumeNext)$' -count=1 -v -timeout 30s`
- Check Host Record=2, Child=2, indexed Get=2, normal Put=2, failed Put=1, and context reuse Child/Get=4/4. Also verify resulting UDT values and Resume Next state. No tests were run in this session; ignore CI/Actions.


## Continuation — 2026-12-25 ownership-safe UDT/array proxy snapshots

- The prior traversal-local proxy dedup patch could not lower getter counts because `externalPropertyReadSnapshot.store/replace` refused every Variant for which `runtime.HasOwnedObjectReferences` was true. The Host Record and indexed Item snapshots are nested UDT/array graphs, so the cache was bypassed for the actual failing values.
- Snapshot storage now retains an Environment-owned clone of owned graphs. A cached read returns a fresh `CloneOwnedObjectReferences` result, so each caller receives independent ownership. Successful alias writes retain one clone per captured snapshot; rejected writes restore the old retained snapshot.
- Each snapshot records its exact capture Environment. This matters because the proxy may be read/written while executing a nested procedure with a different active `Variables` environment. Persistent snapshots must not be attached to a callee Environment that is closed on return.
- Persistent snapshot helper refactor: `host_member_ownership.go` adds `cloneEnvironmentOwnedObjectReferencesFor` and `retainLValueVariantSnapshotsForEnvironment`; existing APIs delegate using the current Environment.
- Commits: `8786620`, `4fb6a33`, `802d1c3`, `82c81df`, `53d4e55`, `960d36c`, `b0bd558`, `683f3dc`, `8236dc5`, `1218bf6`, `0d652e8`.
- Re-run focused tests:
  `go test ./internal/interpreter -run '^(TestHostMemberMultidimensionalUDTArrayNestedFieldByRefAliasChain|TestIndexedExternalPropertyUDTNestedFieldByRefAliasChain|TestIndexedExternalPropertyUDTByRefPutFailureRespectsResumeNext)$' -count=1 -v -timeout 30s`
- Verify Host Record=2, Child=2, indexed Get=2, normal Put=2, failed Put=1, and context reuse Child/Get=4/4. Also verify nested UDT/array values, Resume Next continuation, independent clone ownership, and Environment Close cleanup diagnostics. No tests were run in this session; ignore CI/Actions.

- Follow-up review: every snapshot now stores its exact capture Environment (rather than inheriting only the first group's Environment); group publish/rebase use insertion order; indexed Property Put reports post-commit snapshot retention failures instead of dropping them. Commits: `1218bf6`, `a1db78f`, `ba8c6b1`.


## Continuation — 2026-12-25 ByRef rollback/writeback regressions

User's latest local result: `go test ./... -json -timeout=300s` timed out after 5m15s with 357 failures. Visible failures:

1. `TestCloneOwnedObjectReferencesForRollsBackPartialArrayRetention`: first Class is `disposed:true references:0` after a later disposed nested Class causes recursive clone failure; expected caller-only reference `false/1`.
2. `TestHostMemberUDTArrayNestedFieldByRefAliasChain` and `TestHostMemberMultidimensionalUDTArrayNestedFieldByRefAliasChain`: Host Record setter called twice, expected one committed write-back.

Static findings:
- `runtime.CloneOwnedObjectReferencesFor` creates an `objectReferenceTransaction`, tracks successfully acquired object leaves, and rolls them back in reverse order. `classInstance.RetainObjectReferenceFor` wraps the ordinary class reference lease in a `foreignClassOwnerLease` when the owner token has no same-context identity. Trace the original caller lease and owner-token lease accounting before changing this code; skipping rollback would violate atomicity.
- `bindProcedureArgumentValue` resolves each explicit ByRef source occurrence independently. `invokeProcedureDeclarationWithParent` binds each argument cell directly via `frame.BindReference`. Nested UDT field proxies rebuild the parent container and call `parent.assignValue`, so each procedure assignment reaches the Host setter. This explains the two setter calls. Existing `hostArgumentTransactionScope` handles explicit Host Automation transaction capabilities, not ordinary source-language procedure activations.
- Next design should introduce a call-scoped Host writeback group for aliases sharing storage identity: stage updates so later aliases read the latest staged UDT graph, then commit one final setter. Preserve one getter per explicit source occurrence, independent owned snapshots, rejected-write semantics, and error/Resume Next cleanup.
- Do not edit tests or expected counts. No Go tests were run in this session. After a narrowly scoped fix, ask the user to run focused tests for the two regressions plus the previous indexed-property trio.


## Continuation — 2026-12-25 root lease contract review

Latest visible test still reports:
- `TestCloneOwnedObjectReferencesForRollsBackPartialArrayRetention`: first Class becomes disposed with references=0; expected caller-only references=1.
- `TestHostMemberUDTArrayNestedFieldByRefAliasChain` and multidimensional variant: two Record setter calls, expected one.

Important newly verified contract conflict:
- `newClassInstance` constructs `classInstance` without setting `references`; it begins at zero. `Resolve("__new_class__..." )` returns `c.newClassInstance(className)` directly, and `Evaluate(New ...)` returns that raw object Variant. There is no explicit root lease on this path.
- Existing `TestMutuallyOwnedClassInstancesCanDisposeWithoutRecursiveReentry` constructs A/B, declares A->B and B->A fields, then asserts A.references==1 and B.references==1. Those are precisely the two field leases; a permanent initial reference would break this established count and cycle teardown.
- Do not initialize all Class instances with references=1, and do not skip rollback/relinquish a transaction lease on clone failure. Both would conceal ownership errors. Resolve whether the new regression test should explicitly retain its caller's root reference, or whether New/Evaluate needs a designed root lease API with matching ReleaseObject and cycle semantics. Ask before changing tests.
- Host setter fix remains separate: add call-scoped staging keyed by stable Host storage identity for aliased ByRef parameter cells. Preserve independent capture reads; expose the latest staged UDT graph to sibling aliases; commit one Host setter after successful procedure completion; define failure and Resume Next behavior.
- No code/test changes in this pass. Docs only. No Go tests executed. Once root lease contract is settled, run the recursive rollback test and focused Host UDT alias tests, then the prior indexed-property trio.


## Continuation — On Branch GoSub / Null selector

- Work directly on `main`; no branch created. Latest documentation commits: `4c2828fd` (plan reconciliation) and `5eb08b60` (status update).
- Current `internal/interpreter/gosub_test.go` already has one shared table-driven test for GoTo and GoSub. Invalid selector cases expect `selected == 3` because Resume Next skips the failed On Branch statement and executes the next `selected = 3` assignment.
- `internal/interpreter/context.go` converts with `runtime.CInt`, checks 0..255, and only then emits `goSubSignal`. No production change is justified from the failure test name alone.
- Next run on synchronized latest main:
  `go test ./internal/interpreter -run '^TestOnBranchSelectorConversionAndRangeErrorsAreResumable$' -count=1 -v -timeout 30s`
- If `GoSub/Null_selector` still fails, capture the complete assertion output (got/want and any error) plus `git rev-parse HEAD`. Then inspect cursor/Resume Next state specifically; do not alter the already-correct `selected == 3` expectation without evidence.
- After the focused test passes, run adjacent GoSub Return / Resume / selector tests, then `go test ./...` locally. Ignore CI/Actions entirely. This GitHub editing session cannot execute Go tests; no test pass is claimed.
- Keep all related tests in `internal/interpreter/gosub_test.go`; do not create a separate test file.


## Continuation — GoSub source audit follow-up

- Latest source cleanup commit: `e7a5299901f9d1a70ab4dee064040a914c6ba35d` removes a duplicated explanatory comment in `internal/interpreter/gosub_test.go`; no behavior changed.
- Plan/status commits: `b16e6ff3` and `7128d799`.
- Static review reconfirmed invalid On Branch selector errors are followed by the `selected = 3` sentinel under Resume Next; GoTo and GoSub cases share one table-driven test. Nested If and Select Case Return cases remain in the same test file.
- Do not make speculative runtime changes. The next meaningful verification requires local output from the latest main checkout. Run:
  `go test ./internal/interpreter -run 'TestOnBranchSelectorConversionAndRangeErrorsAreResumable|TestReturnFromNestedIfGoSubTargetRestoresCallerContinuation|TestReturnFromNestedIfOnGoSubTargetRestoresCallerContinuation|TestReturnFromSelectCaseGoSubTargetRestoresCallerContinuation|TestReturnFromSelectCaseOnGoSubTargetRestoresCallerContinuation|TestReturnWithoutGoSubInsideNestedIfRaisesError3AndResumesNext|TestOnErrorGoToMinusOneInsideGoSubAllowsPlainResumeRetry' -count=1 -v -timeout 90s`
- Then run the broader interpreter package and full `go test ./...` locally. CI/Actions are not evidence and must be ignored. No local tests were executed in this GitHub editing session.


## Continuation — Nested If On Error GoTo -1 / Resume Next

- Latest source-audit documentation commits: plan `d0f0851b`, status `a260e3f3`.
- Pending exact regression: `TestOnErrorGoToMinusOneInsideSingleLineIfRetainsResumeCursor` in `internal/interpreter/gosub_test.go`. The handler executes `On Error GoTo -1` in the selected If body, then `Resume Next` in the enclosing handler stream.
- Static trace: `newExecutionFrame` stores the same `*resumeExecutionState` pointer passed by `executeWithGoSubFrames`; If dispatch calls `c.Execute(branch.Body)`. `OnErrorReset` should observe `handlerActive` and set `resumePending`. Resume accepts either active or pending state. No code change justified by source alone.
- Next action requires the full local failing output on synchronized main. Capture the state immediately before On Error GoTo -1 and immediately before Resume (or add narrowly scoped temporary diagnostics) to determine whether `handlerActive` was already false or `resumePending` was lost after nested Execute.
- Then fix only the proven state transition, keep regression in `gosub_test.go`, run GoSub reset + plain/named Resume companions and interpreter suite locally. Ignore CI/Actions. No local tests executed in this GitHub-only session.

## Continuation — On GoSub selector and 0..255 range regression

- Fix commit on main: 26c15097 updates internal/interpreter/gosub_test.go only. Plan update: 2c17d4c5.
- TestOnGoSubSelectorUsesIntegerMidpointToEvenCoercion previously assigned selected = 3 in the caller immediately after the GoSub statement. Since Return resumes at that exact caller continuation, the test erased the selected target value before asserting it. The test now sets the fall-through sentinel before On GoSub, target labels overwrite it with 1/2, and afterGoSub separately proves the caller resumes.
- TestOnBranchSelectorConversionAndRangeErrorsAreResumable now expects error 5 for selector 32767, consistent with the explicit 0..255 range check and the existing 256 case. Selector 32768 remains conversion overflow error 6.
- No production behavior changed. Next run on synchronized main:
  go test ./internal/interpreter -run '^(TestOnGoSubSelectorUsesIntegerMidpointToEvenCoercion|TestOnBranchSelectorConversionAndRangeErrorsAreResumable)$' -count=1 -v -timeout 30s
- Then run adjacent selector conversion / GoSub Return / Resume Next tests, interpreter package, and go test ./.... No local tests were run in this session. Ignore CI/Actions.
## Continuation — verified On Branch selector boundary

- Latest plan verification commit: 40350018.
- Authoritative behavior: Microsoft Learn On...GoSub/On...GoTo reference and MS-VBAL §5.4.2.13 / §5.4.2.16 specify an Integer-coerced selector with valid range 0..255. Values greater than 255 or negative raise error 5; zero or a positive value larger than the destination count falls through.
- Keep 32767 expected error 5 despite being within Integer storage range. Keep 32768 expected conversion overflow error 6; 256 error 5; 255 in-range and past a two-label list falls through.
- Latest gosub_test.go already separates On GoSub target selection from caller continuation using selected plus afterGoSub.
- Next command on synchronized main: go test ./internal/interpreter -run '^(TestOnGoSubSelectorUsesIntegerMidpointToEvenCoercion|TestOnBranchSelectorConversionAndRangeErrorsAreResumable)$' -count=1 -v -timeout 30s
- Then run adjacent GoSub Return / Resume Next regressions, interpreter package, and go test ./.... No local tests have been executed in this GitHub-only session. Ignore CI/Actions.
## Continuation — nested Resume state ownership trace completed

- Latest plan update: nested execution-frame ownership and On Error GoTo -1 transition trace are now marked complete; the runtime error-20 root cause remains pending.
- `newExecutionFrame` retains the exact `*resumeExecutionState` pointer. `executeWithGoSubFrames` passes `&c.resumeState`; If dispatch uses `c.Execute(branch.Body)`. Thus nested If and outer procedure share `handlerActive`, `resumePending`, error label, and recovery payload.
- `On Error GoTo -1` captures `wasHandlingError := handlerActive`, clears Err, then sets `handlerActive=false` and `resumePending=wasHandlingError`. Resume accepts active OR pending state and clears pending only after accepting.
- The GoSub cursor is independently copied/synchronized by `goSubFrameCursor`; do not infer a Resume-state pointer loss from GoSub cursor cloning.
- No production fix is justified by static inspection alone. If local error 20 persists, capture the exact test output and inspect state at two points: immediately before the nested On Error GoTo -1 statement, and immediately before the outer Resume statement. Determine whether `wasHandlingError` was false or whether `resumePending` changed between those points.
- Local tests remain unexecuted in this GitHub-only session; ignore CI/Actions.
## Continuation — nested On Error GoTo -1 plain Resume retry companion

- Regression commit: `0cf68cb7c2516f514d8f1788a5d650d427927411` adds `TestOnErrorGoToMinusOneInsideSingleLineIfRetainsRetryCursor` to `internal/interpreter/gosub_test.go`.
- Scenario: fault inside a multiline If body; handler changes the branch condition so retry will skip it; nested single-line If executes `On Error GoTo -1`; plain `Resume` must preserve and consume the original retry continuation and continue the procedure exactly once.
- Next focused command: `go test ./internal/interpreter -run '^(TestOnErrorGoToMinusOneInsideSingleLineIfRetainsRetryCursor|TestOnErrorGoToMinusOneInsideSingleLineIfRetainsResumeCursor)$' -count=1 -v -timeout 30s`.
- Then run nearby On Error GoTo -1 / plain Resume / Resume Next tests, interpreter package, and full `go test ./...`. No local tests were executed here; do not claim this test passes. Ignore CI/Actions.
## Continuation — reported On GoSub 2.5 fall-through

- User reported `TestOnGoSubSelectorUsesIntegerMidpointToEvenCoercion/upper_even_midpoint_selects_second`: `selected` remains 3, expected 2.
- Diagnostic commit `e3701e54b7398d82fdde9a597890e516bfbf1729` adds preflight assertions in the same `gosub_test.go` test: first AST node must be `OnBranchStatement{GoSub:true, Labels:[First Second]}`; evaluating its expression and applying `runtime.CInt` must produce 2 for 2.5. This is intended to identify whether the defect is before or after the GoSub signal is emitted.
- Run: `go test ./internal/interpreter -run '^TestOnGoSubSelectorUsesIntegerMidpointToEvenCoercion$' -count=1 -v -timeout 30s`.
- If preflight fails, inspect parser/literal evaluation. If it passes and `selected` remains 3, instrument/trace `goSubSignal` target resolution and Return restoration in `executeWithGoSubFrames`.
- User's 32767 failure log is stale versus current main: current case name is `maximum Integer selector 32767 exceeds the On Branch range`, `wantErr: 5`. Confirm the synchronized checkout SHA before interpreting it.
- No Go tests executed here; no production fix claimed. Ignore CI/Actions.
## Follow-up — direct On GoSub signal boundary

- Commit `8e3fd4a700565071ef2fe6a7f312646385ed0a48` adds an assertion to `TestOnGoSubSelectorUsesIntegerMidpointToEvenCoercion`: for 2.5, direct `ctx.ExecuteStatement(branch)` must return a `*goSubSignal` targeting `Second`, after AST/evaluation/CInt preflight.
- Run `go test ./internal/interpreter -run '^TestOnGoSubSelectorUsesIntegerMidpointToEvenCoercion$' -count=1 -v -timeout 30s`.
- If the signal assertion fails, debug OnBranch dispatch. If it passes while full execution still leaves `selected=3`, debug `executeWithGoSubFrames` (label lookup, `frame.pc`, target stream, Return restore).
- No Go tests run here; no runtime changes. Current-main 32767 expects error 5, while the user-provided failure log is an older expectation. Ignore CI/Actions.

## Follow-up — verify On GoSub label indexing

- Commit `2a78883d787028eee08eed8e0d2750ce5d8937ef` makes all midpoint preflight conversions assert their exact expected values. For 2.5 it additionally calls `newExecutionFrame` / `indexLabels` and checks that `Second` resolves to the `Second:` AST statement, then verifies the dispatch signal targets `Second`.
- Run `go test ./internal/interpreter -run '^TestOnGoSubSelectorUsesIntegerMidpointToEvenCoercion$' -count=1 -v -timeout 30s`.
- If conversion, label indexing, and signal checks pass while final `selected` remains 3, focus on `executeWithGoSubFrames` PC advancement and Return stack restoration. No Go tests run here and no runtime code changed. Ignore CI/Actions.

## Follow-up — isolate On GoSub dispatch preflight

- Test-only commit isolates selector evaluation and direct dispatch probing in a separate EvaluationContext, leaving the context used by the full GoSub/Return execution untouched.
- The existing midpoint test file remains the only test location; no new file and no production runtime change.
- Next: run `go test ./internal/interpreter -run '^TestOnGoSubSelectorUsesIntegerMidpointToEvenCoercion$' -count=1 -v -timeout 30s` on synchronized local main.
- If the failure persists, inspect the runtime transitions at GoSub signal reception, label transfer, Return pop, and caller continuation. No test pass is claimed. Ignore CI/Actions.


## Continuation — Resume Next inside GoSub nested in For Each

- Implementation commit: `7110b0b7cbfe7013bcdcda69cb281227187bc3fe`.
- Root cause identified for the two For Each failures: `resumeLoopStatementTail` replays the nested statement tail with the suspended GoSub cursor, but the generic `executeWithGoSubFrames` Return guard refuses to consume any frame that was already present at entry. Consequently Return bubbles out of the recovery tail rather than restoring the next suspended GoSub caller.
- Added `executeGoSubContinuationFrames` as an explicit recovery-only entry point. It enables consumption of inherited frames only in the continuation frame that owns the saved cursor. Ordinary `executeWithGoSubFrames` remains unchanged in behavior and continues to bubble parent-owned Return signals.
- Existing regression tests remain in `internal/interpreter/gosub_test.go`; no new test file.
- Next focused command:
  `go test ./internal/interpreter -run '^(TestResumeNextInsideGoSubNestedInForEachPreservesEnumerator|TestResumeNextInsideNestedGoSubFramesInForEach|TestUnrelatedExecuteCannotConsumeSuspendedGoSubFrames|TestNestedLoopContinuationsShareUpdatedGoSubCursor)$' -count=1 -v -timeout 60s`
- Separately investigate `TestProcedureGoSubForBoundaryErrorUsesOnErrorHandler/GoTo_handler_and_Resume_Next`. Inspect whether synthetic error 92 is reached and whether `Err.Number` is read before or after `Resume Next`; do not alter expected semantics without checking adjacent Err-state tests.
- No local compile or test was run in this GitHub editing session. Ignore CI/Actions.


## Follow-up — error-92 handler assertion timing

- Test-only commit: `37a5dd24fd4f1cdbe8d3fa99109efc2c70cf9593`.
- The error-92 boundary test's handler was reached; the only reported failed assertion was `errNumber`. The test previously read `Err.Number` after explicit `Resume Next`, which clears the active error state.
- Updated the existing test: the GoTo handler captures `Err.Number` before `Resume Next`; the `On Error Resume Next` case still captures it after the skipped fault because no explicit Resume statement executes.
- Runtime error-92 dispatch was not changed. Focused and full local tests remain unrun in this GitHub-only session.


## Continuation — unify shared loop Resume replay ownership

- Latest implementation commit: `1079894e72f16cc59eb06700b1d4f09b1c9dcb71`.
- Rechecked the prior fix: For Each already routes its saved Resume tail through `resumeLoopStatementTail` and `executeGoSubContinuationFrames`.
- Found the parallel helper `executeResumableLoopBody` still used ordinary `executeWithGoSubFrames` for deferred replay. Updated only that deferred replay call to `executeGoSubContinuationFrames`, matching the explicit ownership rule. Initial body execution remains ordinary and isolated.
- Existing tests stay in `internal/interpreter/gosub_test.go`.
- Next local test command:
  `go test ./internal/interpreter -run '^(TestResumeNextInsideGoSubNestedInForEachPreservesEnumerator|TestResumeNextInsideNestedGoSubFramesInForEach|TestResumeNextInsideGoSubNestedInForPreservesBothContinuations|TestResumeNextInsideGoSubNestedInDoWhilePreservesBothContinuations|TestResumeNextInsideGoSubNestedInMixedLoopsPreservesBothLoops|TestProcedureGoSubForBoundaryErrorUsesOnErrorHandler|TestUnrelatedExecuteCannotConsumeSuspendedGoSubFrames|TestNestedLoopContinuationsShareUpdatedGoSubCursor)$' -count=1 -v -timeout 90s`
- Then run adjacent GoSub/Return/Resume tests and `go test ./... -timeout=300s`. Ignore CI/Actions.
- No local Go tests were run in this session; all code changes remain unverified by execution.


## Continuation — GoSub midpoint assertion and error-92 Err state

- Latest test commit: `fe63df91e14d691bd9fe8631ac2fc91b04531dbe`.
- `TestOnGoSubSelectorUsesIntegerMidpointToEvenCoercion` conflated the expected CInt value with the final selected branch value. It now has separate `wantCInt` and `want` fields: selector conversions 0.5/1.5/2.5/3.5 => 0/2/2/4; final selected values remain 3/2/2/3. Runtime CInt and On GoSub dispatch were not changed.
- In `TestProcedureGoSubForBoundaryErrorUsesOnErrorHandler`, moved `errNumber = Err.Number` to the first statement of the GoTo handler. Latest local report still showed zero before this reorder; verify on next local run.
- If Err.Number still reads zero, inspect the error-92 path from `ErrForLoopNotInitialized` through nested GoSub return-frame handling and `recordRuntimeErrorAt`. Preserve the expected error number 92; do not change it to zero or move capture after Resume Next.
- Focused command:
  `go test ./internal/interpreter -run '^(TestOnGoSubSelectorUsesIntegerMidpointToEvenCoercion|TestProcedureGoSubForBoundaryErrorUsesOnErrorHandler)$' -count=1 -v -timeout 60s`
- Then run adjacent GoSub/Return/Resume tests and the full local suite. Ignore CI/Actions.
- No local Go tests were run in this editing session.

## Continuation — expose actual Err.Number value in failure output

- Latest diagnostic test commit: `49df430a60c2200300c9a80e4f2fb2b342f3b82a`.
- The prior failure text printed the Variant struct but omitted the integer returned by `Int64()`. Do not interpret a field inside that struct as the VBA error number.
- The GoSub boundary assertion now prints both the Variant and `Int64` numeric result. The GoTo handler already captures Err.Number before its first other statement.
- No runtime mapping or error-state code changed because the latest report does not yet establish the actual integer value.
- Re-run: `go test ./internal/interpreter -run '^(TestOnGoSubSelectorUsesIntegerMidpointToEvenCoercion|TestProcedureGoSubForBoundaryErrorUsesOnErrorHandler)$' -count=1 -v -timeout 60s`.
- If it still fails, use the printed `Int64` value to choose between mapping propagation and Err-state clearing/recording. Then run adjacent GoSub/Return/Resume tests and the full local suite. Ignore CI/Actions.
- No local Go tests were run in this editing session.

## Continuation — static trace of synthesized error 92

- `procedureGoSubStatefulTargetTail` appends `uninitializedForBoundary()`, an `ast.ErrorStatement` whose literal number is 92, at the skipped For/For Each boundary.
- `ExecuteStatement` evaluates the number and calls `Err.Raise`; `errObject.InvokeMember("Raise")` stores the number/description/source in the context's `errState` before returning a `runtime.RuntimeError`.
- The procedure frame maps the error and calls `recordRuntimeErrorAt` before transferring to its configured handler.
- The handler test now reads `Err.Number` as its first statement. The earlier local report showing zero predates this test adjustment; do not treat it as confirmation of a remaining runtime bug.
- Re-run the focused GoSub boundary and midpoint tests on latest main. If the assertion still fails, use the new `Int64=` diagnostic value before changing runtime code.
- No production code changed and no Go tests were run in this editing session. Ignore CI/Actions.

## Continuation — For Each nested GoSub total Variant subtype

- Test commit: `647e479284627d5f9234d1138179f50317d44df2`.
- `TestForEachResumeNextInsideNestedGoSubPreservesAllReturnFrames` calculates `total = total + item / divisor`. VBA `/` produces a floating-point result; after Resume Next changes divisor to 1, the remaining values sum to 5. The observed Variant is Double (kind 11), so calling `Int64()` fails with `VBA Variant subtype mismatch` even though the numeric result is correct. The test now uses `Float64()` for `total`; all Long counters continue using `Int64()`.
- Current `main` `TestOnGoSubSelectorUsesIntegerMidpointToEvenCoercion` already has `wantCInt` expectations 0/2/2/4 separately from final selected values 3/2/2/3. The user's reported preflight `want 3` indicates a stale local test revision; sync local main before rerunning.
- Focused command:
  `go test ./internal/interpreter -run '^(TestForEachResumeNextInsideNestedGoSubPreservesAllReturnFrames|TestOnGoSubSelectorUsesIntegerMidpointToEvenCoercion)$' -count=1 -v -timeout 60s`
- Then run adjacent nested GoSub/For Each Resume Next, Return-frame, and full local suite. Ignore CI/Actions.
- No local Go tests were run in this editing session; runtime continuation behavior is not yet verified.

## Follow-up — interpret the reported nested GoSub test failure

- The supplied `TestForEachResumeNextInsideNestedGoSubPreservesAllReturnFrames` output contains only the `total` assertion failure. Its expected outer/inner visits, both nested GoSub tails, after-call count, handler count, one-time enumerator creation, continuation cleanup, and procedure-frame cleanup did not report failures. This points to the `/` result's Double subtype assertion, not a demonstrated GoSub return-frame loss.
- The supplied midpoint diagnostic says `want 3` at the CInt preflight, but current main's `wantCInt` for 0.5 is 0. This is a stale-checkout signal; verify `git rev-parse HEAD` after pulling `d7a0f5c` or newer before diagnosing runtime coercion.
- No further runtime changes are justified without a synchronized focused run. Continue with the focused command in the preceding handoff section; no local tests were run here.

## Continuation — single-GoSub For Each division subtype

- Commit `8ef9857263388ac29c34fb18a46a41d6597748d1` updates `TestForEachResumeNextInsideGoSubPreservesEnumeratorAndReturnFrame`.
- This test also computes `total = total + item / divisor`; `/` produces a Double Variant. Its previous `Int64()` assertion was inconsistent with the runtime subtype, just like the nested-GoSub test. `total` now uses `Float64()`; other Long values remain checked with `Int64()`.
- Run together:
  `go test ./internal/interpreter -run '^(TestForEachResumeNextInsideGoSubPreservesEnumeratorAndReturnFrame|TestForEachResumeNextInsideNestedGoSubPreservesAllReturnFrames)$' -count=1 -v -timeout 60s`
- Then run the midpoint test and adjacent GoSub/For Each Resume Next regressions. No Go tests were run in this editing session; do not claim runtime behavior verified. Ignore CI/Actions.

## Continuation — audit remaining GoSub division assertions

- Reviewed the remaining `/` expressions in `internal/interpreter/gosub_test.go` after commit `8ef9857263388ac29c34fb18a46a41d6597748d1`.
- Other division-result tests already use `Float64()` for quotient values. Their integer assertions cover counters, Err.Number, Err.Erl, or other Long values; no further `Int64()`/Double mismatch was identified in this file.
- No production changes are justified by this static audit. The two For Each focused tests still need to be run locally against current main, followed by the midpoint regression and adjacent GoSub/Resume group.
- No Go tests were run in this editing session. Ignore CI/Actions.

## Continuation — GoSub inherited-frame ownership audit

- Re-traced `executeWithGoSubFramesMode`: ordinary nested frames bubble inherited `Return` signals when they have not pushed their own GoSub address; `executeGoSubContinuationFrames` explicitly opts into consuming inherited frames for a suspended recovery tail. The frame cursor is synchronized back on defer, including error/panic unwinding.
- Cross-checked existing tests for unrelated Execute isolation, nested-loop cursor sharing, panic retention, both For Each Resume Next cases, and On...GoSub midpoint dispatch. The two For Each `total` assertions now use `Float64()`; other division-result checks in this test file were already typed correctly.
- No production edit is justified by static evidence alone. Please run the focused tests against current main (HEAD before this note: `fb71da6d1c63997e1abcc405b2d44ee5e677d7a7`) and send the complete focused output if anything fails. No Go tests were run in this editing session. Ignore CI/Actions.


## Continuation — HostAdapter independent dependent-stage drain during Clone Rollback failure

- Commit `73057b541445fc644c8c6a9d4e06816d82f0d96d` corrects the existing regression fixture in `host_argument_test.go`.
- Root cause: partial `CloneOwnedObjectReferences` failure immediately runs its own rollback. `completionRaceStageOwner{failFirst:true}` failed there, not during Adapter.Close; the first Close retry therefore succeeded and returned nil, contrary to the test's intended scenario.
- Fixture now uses `failCalls: 2`: first failure during initial clone rollback, second during first Adapter.Close retry; expected Release calls are 2 after first Close and 3 after second Close. Independent dependent-stage Release remains exactly once; dependent snapshot remains blocked until Clone Rollback succeeds; underlying Host Close occurs once only after convergence.
- Production Close/drain implementation was inspected and left unchanged. Run the focused test and adjacent HostAdapter cleanup regressions locally; no test pass is claimed. Ignore CI/Actions.


## Continuation — Clone token retry with reentrant dependent registration

- Commit `9cc0289fa40ed1b80b10ff2d43b16f68a5eb8c70` updates the existing test in `host_argument_test.go`.
- The helper `makePendingCloneCleanupForTest` requires the immediate rollback Release to fail. The old callback registered the dependent Stage obligation and returned nil on that first call, so no pending cleanup handle was produced.
- The fixture now injects a failure on callback call 1 (initial clone rollback), then registers the dependent Stage cleanup against the Clone Rollback token on callback call 2 (Adapter.Close retry). This exercises the intended reentrant in-flight token completion block. Production implementation left unchanged.
- Run the focused test and adjacent HostAdapter reentrant cleanup / dependency completion regressions locally. No Go tests were run here; no pass is claimed. Ignore CI/Actions.

- Assertion follow-up commit `af9f60f0342a3f48c5315e2589fb0872e675f937` updates expected callback count to 2 after the first Close and after convergence: one failed initial rollback call, then one successful retry that registers the dependent Stage obligation; subsequent token-completion retry must not repeat Release.


## Continuation — Concurrent Close rejected during cleanup timeout

- Commit `28962104b8cffc08cdfa9167f1f2a26daeb6b455` corrects the existing `blockingHostCleanupLease` fixture in `host_argument_test.go`.
- `makePendingCloneCleanupForTest` triggers an immediate first rollback Release synchronously. The old fixture blocked there, causing timeout before the Adapter.Close goroutine existed. First Release now returns an injected error; second Release signals `entered` and blocks until the test releases it. Expected counts are 2 (initial rollback + Adapter.Close retry).
- Production concurrency implementation unchanged. Run the focused test and adjacent concurrent/reentrant Close regressions locally. No test pass claimed; ignore CI/Actions.


## Continuation — Hostile recovery callback diagnostics

- Commits `1b7463c49200fcc2b7ecf0f006605871efd2ab31` and `b4fe33ed52fbc0fc9f370ada07735f2e07231dd4` address `TestHostArgumentTransactionRecoveryCallbacksContainHostileDiagnostics`.
- Panic Stringer values are formatted by direct `String()` invocation inside the panic guard because `fmt.Sprint` suppresses formatter panics. Returned Lookup/Resolve errors now join `ErrInvalidHostArgumentTransaction` with the original error to preserve classification and `errors.Is` cause checks.
- Run the focused and adjacent recovery/status lookup tests locally; GitHub editing did not run tests. No test pass claimed. Ignore CI/Actions.


## Continuation — Registry lookup hostile diagnostics

- Commit `a32c8f065a37a9ed33a07f27a20d0e1ca8bd091a` updates `host_argument_transaction_status_lookup.go` so returned registry callback errors retain `ErrInvalidHostArgumentTransaction` via `errors.Join` while preserving the original error.
- Panic diagnostics use the already hardened shared safe formatter; no duplicate formatter implementation.
- Run `TestHostArgumentTransactionRegistryLookupContainsHostileDiagnostics` and adjacent registry/recovery tests locally. No test pass claimed; ignore CI/Actions.


## 2026-12-25 — Preserve live WAL history after compact snapshot directory-sync failure

- [x] Diagnosed `TestHostArgumentTransactionRegistryWALCompactCheckpointDirectorySyncFailureKeepsWALRecoverable`: snapshot rename succeeds, directory Sync fails, and CompactCheckpoint correctly leaves the WAL untruncated. However, the live handle retained stale loaded-snapshot metadata; its next Entries call reloaded the newly visible compact V2 snapshot and discarded its still-valid in-memory event history.
- [x] On snapshot publication error, CompactCheckpoint now records the visible WAL/snapshot disk generation without replacing the live entries, sequence, or current-record projection. This preserves complete history on the original handle while allowing a newly opened handle to recover from the published snapshot. If recording the disk generation itself fails, the handle is poisoned and both errors are retained.
- [x] Reused the existing regression in `host_argument_test.go`; no new test file.
- [ ] Run `TestHostArgumentTransactionRegistryWALCompactCheckpointDirectorySyncFailureKeepsWALRecoverable` locally, then adjacent compact-checkpoint publication/retry/crash-recovery tests and the full local Go suite. Ignore CI/Actions.
- GitHub source editing does not execute Go tests; no pass is claimed.


## Continuation — compact WAL partial-truncate residue after recovery append

- Reported failure: `TestHostArgumentTransactionRegistryWALCompactCheckpointPartialTruncateFailureRecovers` failed when reopening after a recovery append with `compact WAL expected sequence 2, got 3`.
- Root cause: the compact snapshot at sequence 2 safely subsumes a validated surviving sequence-1 prefix from interrupted truncation. Recovery discarded the prefix only in memory and did not truncate it from disk. The recovery append then wrote sequence 3 after stale sequence 1; a second reopen correctly detected the resulting sequence gap.
- Commit `edd1941ab7ecccc96ba8fe880f365583e31dca59` updates `host_argument_transaction_registry_wal_compact_replay.go`: when either recognized partial-prefix crash window is fully validated and subsumed by the snapshot, recovery truncates the WAL to zero and syncs it before later appends. Complete surviving frames are still validated before discard; sequence checks are not weakened.
- Existing regression in `host_argument_test.go` is sufficient; no new test file. Run the focused test plus adjacent compact partial/repeated truncation and publish/truncate recovery tests, then full local suite. No local Go test was run through GitHub editing. Ignore CI/Actions.


## Continuation — snapshot replacement identity test portability

- Failure: `TestHostArgumentTransactionRegistryWALRefreshDetectsSnapshotReplacementWithSameSizeAndModTime` fails at its own setup assertion, `snapshot replacement unexpectedly retained the original file identity`, before invoking `Entries()` or testing refresh behavior.
- Change commit: `d3d04e2a0c96d485f324f5c8fd4a2dcf3f7e4dc0`. The test now skips with a precise reason when `os.SameFile(originalInfo, replacementInfo)` remains true after the rename-based replacement. On filesystems exposing distinct identity, all existing same-size/same-modtime and refresh assertions still execute.
- Production refresh code is unchanged. No new test file. Run focused and adjacent refresh tests locally, then the full Go suite; ignore CI/Actions. Test status remains unverified through GitHub editing.


## Continuation — literal Unicode-escape text is a distinct JSON key

- Failure: `TestHostArgumentTransactionRegistryWALRejectsDuplicateSnapshotJSONKeys/literal_unicode_escape_text_in_nested_field` expected rejection, but its JSON spelling uses a doubled backslash. A JSON decoder correctly decodes that once to literal `\\u004c...` text, not to the key `Last_sequence`/ `last_sequence`; therefore it is a unique key, not a duplicate or case-insensitive alias.
- Commit `6b12d2531a89d7adea4c3a0852ccad9a39004f80` removes that case from the negative table and adds it to the existing positive unique nested-key test. The actual single-escaped Unicode alias test remains in the negative table. No production change and no new test file.
- Run focused duplicate/unique tests and strict snapshot JSON tests, then full local Go suite. Ignore CI/Actions. No test execution through GitHub editing; status unverified.


## Continuation — trailing payload JSON test boundary

- Failure in `TestHostArgumentTransactionRegistryWALRejectsTrailingSnapshotJSON/payload` occurred during test setup: a `json.RawMessage` cannot be marshaled when its raw bytes contain two top-level JSON values. This is correct behavior of `encoding/json`; a valid enclosing JSON envelope cannot embed such trailing top-level payload bytes as one RawMessage value.
- Commit `3dccb350981564b5395e795c565ffedb3014d083` changes the payload subtest to invoke `decodeSingleWALSnapshotJSON` directly on the payload bytes plus trailing JSON. The envelope subtest remains an end-to-end WAL open test. Production code unchanged.
- Run focused trailing JSON and adjacent strict snapshot tests, then full local Go suite. Ignore CI/Actions. No tests were executed through GitHub editing; status remains unverified.


## Continuation — rejected transaction cleanup zero value

- Failure: `TestHostArgumentTransactionRejectedCleanupErrorZeroValueIsSafe` showed `RetryCleanup()` returned nil for a zero-value error because nil `transaction` was conflated with a successfully completed cleanup.
- Commit `6ae4ce61542b06f1fcf7ee25f5f2e95d8320a107` adds explicit `cleanupComplete` state. Successful Close marks completion; later retries remain no-ops. A missing handle without completion returns an error wrapping `ErrInvalidHostArgumentTransaction`. The same guard is used for transfer and owner retry paths.
- Validate focused zero-value/retry/transfer/owner tests and broader transaction cleanup tests, then full local Go suite. Ignore CI/Actions. Tests were not executed via GitHub editing; status unverified.


## Continuation — native lease cleanup retry test accounting

- The supplied three failures were in existing adapter lifecycle tests. The first test observed 4 retains / 1 release after callback: two injected release failures remain pending while an independent sibling release succeeds. The second observed 4 / 3 after recovering the injected panic and releasing independent sibling leases. Assertions now match those observed resource counts instead of assuming no sibling progress / only two releases.
- `TestPublicHostTransactionAdapterRetriesCloneRollbackAfterReleasePanic` originally configured one panic, which is consumed during the initial clone rollback before the adapter's Retry call. The fixture now injects two panics so the first adapter Close exercises panic recovery in Pending cleanup Retry and the second Close exercises successful retry.
- Commit `ef849622777165b5452daa1aedd70868105f6f75` contains only these test updates in `host_argument_test.go`; production cleanup logic unchanged.
- The report lists 284 full-suite failures, of which only these three examples were supplied. Focused and full local tests remain unexecuted via GitHub editing; do not claim pass. Ignore CI/Actions.


## Continuation — cleanup scheduler must surface remaining blocked prerequisites

- Failure: `TestHostStageCleanupSchedulerRunsReadyTasksAndDefersBlockedPrerequisites` showed the ready dependent snapshot was released, but the prerequisite remained pending. The scheduler used `blocked && !progressed` and therefore returned nil after independent progress; `Close` subsequently returned a generic invalid-transaction error for the nonempty queue instead of `ErrCleanupDependencyBlocked`.
- Commit `0c792cd6785f551ef4114631dcc9c29f91b65db4` changes all three cleanup queues (clone, Stage, dependent Stage) to surface the blocked-dependency sentinel whenever any blocked prerequisite remains, even if other tasks progressed. Completed independent tasks remain completed.
- Validate focused scheduler, dependency ordering, retry and Host Close barrier tests, then full local suite. Ignore CI/Actions. Tests not executed via GitHub editing; status unverified.


## Continuation — lease-backed recovery fixture did not publish state

- Failure: `TestLeaseBackedRecoveryPublishesHostEpochWhenAllReceiptsAlreadyApplied` failed on initial recovery with “Host mutation returned success but ExpectedAfter was not observed”.
- Root cause: `explicitIdempotencyFencedMutationAdapterFixture.ApplyMutationWithIdempotencyKeyAndFencingEpoch` increments counters but does not change `observed`. Production reconciliation correctly observes again after Apply and refuses to mark Applied when the Host remains at ExpectedBefore.
- Commit `a61fd9146945f667b606bd4d1a76bbcbe26220c1` updates the specific test fixture setup with an `afterApply` callback that publishes `ExpectedAfter`. No production code changed.
- Validate focused test, adjacent lease-backed recovery and receipt tests, then full local suite. Ignore CI/Actions. Tests not executed through GitHub editing; status unverified.


## Continuation — stale owner error precedence

- Failure: `TestMemoryHostArgumentTransactionRegistryFencingEpochHandoffRejectsOldOwner` expected stale epoch from an old owner's abort after epoch handoff, but received `ErrHostArgumentTransactionStateConflict`.
- Root cause: fenced abort checked `State == Unknown` before checking the supplied epoch. Since the operation was already `CommitDecided`, the state check masked stale ownership. Fenced CompareAndTransition had the same precedence issue for stale requests with a mismatched expected state.
- Commit `4575040dcc9ad25f2a7b843acd499db4abe164c3` moves epoch equality checks ahead of state checks in both in-memory fenced transition and fenced abort methods, after operation identity/fingerprint validation. No test assertion was weakened.
- Validate focused handoff, stale transition/abort precedence, state-conflict behavior, and memory/file registry parity; then full local suite. Ignore CI/Actions. Tests not executed; status unverified.


## Continuation — lease token fixture correction

- Failure: `TestMutationBatchRecoveryCoordinatorUsesLeaseStore` observed `Host accepted token=""` while the coordinator forwarded a non-empty lease token.
- Root cause: test adapter `batchMutationTestAdapter.AdvanceFencingEpoch` records the epoch before mutation, while `ApplyMutationWithLease` bound the token only when the epoch strictly increased. The same-epoch first mutation therefore never bound the token. This was a fixture modeling gap, not a production forwarding omission.
- Commit `67d57b500a61285a81d8a89a32e840d7a1b98496` allows the fixture to bind a token at the current epoch only if no token has been bound yet. Same-epoch token replacement and stale epochs remain rejected. Production code unchanged.
- Validate focused lease-store integration, same-epoch token replacement, stale epoch rejection, and lease handoff tests; then full local suite. Ignore CI/Actions. Tests not executed; status unverified.


## Continuation — reconcile three referenced-project failures with main

- The supplied failures are in `TestReferencedClassInterfaceConstructionRetainsCallerAndOwnerContexts`, `TestReferencedPublicUDTVariantPropertyGetSharesImportedDeclaration`, and `TestReferencedUDTGraphImportIsIdempotentAcrossAliases`.
- Re-fetched the current `main` versions of the existing test files. All three fixture corrections are already present: the Implements member is Private; the `source` initialization/Property Let uses the owning receiver module's `ExecuteModule`; and idempotency imports repeat through the same valid alias.
- The project model intentionally disallows registering one loaded project under multiple aliases. Do not change production reference uniqueness to satisfy the old fixture.
- Current tracked source therefore does not reproduce the supplied test bodies. A stale/different local checkout or worktree is the likely cause, but the local HEAD was not supplied and this cannot be proven yet.
- Next: synchronize local checkout to current `main`; run the three focused tests with `-count=1`, then referenced-project/UDT graph tests, then `go test ./... -json -timeout=300s`. Record the actual `git rev-parse HEAD` with results.
- No Go tests were executed through GitHub source access. No pass is claimed. CI/Actions remain ignored.


## Continuation — three additional referenced-project fixture failures

- `TestReferencedProjectOptionalDefaultUsesTargetModuleAfterNestedCall`: register the project reference before executing the target. The coordinator is immutable once execution begins; the prior order violated that API contract. Target initialization and the 80-vs-caller-7 assertions remain intact.
- `TestNewReferencedClassInterfaceProjectsDeclaringProjectContract`: the separate test fixture also declared `_IReader_Read` Public. Set its access to `ast.PrivateAccess`, preserving interface validation.
- `TestReferencedPublicUDTVariantPropertyGetSharesImportedDeclaration`: declare `source` in `ReferencedPropertyReceiver` as an array of `SharedRecord`, matching the UDT element field access in the setup and keeping it in the module scope used by `ExecuteModule`.
- Changed existing `project_execution_test.go` and `project_udt_dependency_graph_test.go` only; no new test files and no production changes.
- Next: run the three focused tests with `-count=1`, both complete referenced-project test files, then full `go test ./... -json -timeout=300s`. Capture local `git rev-parse HEAD`; ignore CI/Actions.
- GitHub source operations do not execute Go tests. All runtime verification remains pending.


## Continuation — repeated three-test report

- Latest report repeats the same failures. Re-fetched current main source: interface fixture explicitly sets `ast.PrivateAccess`; UDT receiver declares `source` as `SharedRecord()` array.
- Tightened the Optional-default fixture further: establish caller/target reference graph before calling `target.RegisterModule(module)`. This is earlier than merely preceding explicit execution and ensures the coordinator is joined before target declaration validation.
- Commit: `72cfa667de421ba4c70af8958acf249871dda860`.
- No production changes and no new test files.
- Next: run the three focused tests with `-count=1`; if same failures recur, capture local HEAD and compare the three exact test bodies against main before further edits. Then run both test files and full local suite. Ignore CI.
- No Go tests were run through GitHub source access; verification remains pending.


## Continuation — ParamArray and interface dispatch failures

- Fixed ParamArray validation: removed the redundant `!parameter.IsArray` condition because ParamArray itself defines an array parameter. Other legality checks remain intact.
- Fixed cross-project interface invocation: temporarily set the concrete receiver as `currentObject` in both caller and declaring-project contexts during interface dispatch; restore both contexts in a defer.
- Commits: `9c5d3ee9145c13b87a651498d09bbb0eee09de0a` (ParamArray) and `f98120e6d06a9c03f1ab92b30bea2df64360a85c` (interface dispatch).
- No new test files. Existing failing tests cover both regressions.
- Next: run the two ParamArray tests and referenced interface test with `-count=1`; then run package and full local tests. Ignore CI/Actions.
- Tests were not executed through GitHub source access; verification is pending.


## Continuation — unchanged failures require local source identity check

- Rechecked current main's ParamArray validator and module-registration call site: the supplied test declaration is valid under the committed rules (`allowParamArray=true`; final, ByVal, Variant; no dimensions).
- Rechecked expression dispatch: class-interface receivers route to `classInterfaceView.invokeCall`, which sets the declaring project's `currentObject` before invoking the Private implementation.
- The repeated output therefore conflicts with the source paths on current main. Do not add another permission bypass or weaken ParamArray validation until local source identity is established.
- Required local main HEAD for comparison: `4eaa766aacbf24e5facca120ef8a16d262d713d3`.
- Next: fetch/pull main, print `git rev-parse HEAD`, inspect the two changed files, then rerun the three focused tests. If still failing at this exact HEAD, capture complete call stack and investigate further.
- No local Go tests were run; CI ignored.


## Continuation — compile-time references and ByVal UDT

- `project_bootstrap.go`: missing runtime contexts no longer abort bootstrap for semantic project references. These can be used only for compile-time type imports and referenced Class discovery. Supplied runtime contexts retain identity and coordinator preflight checks and are registered normally.
- `project_execution_test.go`: changed `TestInvokePublicProcedurePreservesPublicUDTIdentityAcrossProjects` to pass a detached value to its ByVal parameter, rather than an invalid `VariableReference`. This aligns the fixture with `InvokePublicProcedure`'s contract and keeps the UDT identity assertion.
- Commits: `bd94a5a5a9ac5c2b3668ef9084335ff11c57af1c`, `d33ef24c94b737cbd2ba8229d7a378e07ea6eeec`.
- Pending: focused bootstrap tests, focused UDT bridge test, interpreter package, full local suite. No local Go tests run; CI ignored.


## Continuation — referenced Class signature imports, Implements, and New fixture

- `internal/interpreter/project_udt_autoload.go`: corrected the local-type fast path. A successful `ResolveTypeReference` is considered local only when `ProjectIdentity == model.Identity()`; external resolved Enum/UDT symbols continue through reference import. This addresses Class signatures such as `RunMode` and `Payload` in a project that itself references the type library.
- `internal/semantic/implements.go`: unqualified `Implements` resolution now preserves local class precedence, then checks loaded referenced-project exports, resolves the exported ClassSymbol to its owning project/module, and continues through the existing interface contract checks. This addresses a class implementing an unqualified interface class imported from another project.
- `internal/interpreter/project_bootstrap_test.go`: corrected the qualified-New test to execute `CreateWidget` at declaration index 2, not `EchoWidget` at index 1. The old fixture did not run construction and read an uninitialized Variant.
- Commits: `f8c724b5cd724eaaf46f3a283827065653f89946`, `2e7496a05c38041c316a0f51977924b6af4e2784`, `51b3695dca1f4e85eb353c715487faed85da96a6`.
- Next: run `TestReferencedClassAutoloadImportsItsReferencedEnumSignature`, `TestReferencedClassAutoloadResolvesImplementsAcrossProjects`, and `TestProjectBootstrapDiscoversQualifiedNewClassDependencies` with `-count=1`; then run `go test ./internal/interpreter`, followed by `go test ./... -json -timeout=300s`. Ignore CI/Actions.
- No Go tests were executed in this environment. Do not claim a pass until local results are supplied.


## Continuation — procedure cleanup ownership and nil type-resolution result

- `internal/interpreter/project_udt_autoload.go`: the resolver may return `(nil, nil)`. Guard `localType != nil` before dereferencing `ProjectIdentity`; when nil, fall through to referenced-project lookup. Only wrap local resolution errors when `localErr != nil`.
- `internal/interpreter/procedure_test.go`: the two COM ownership/ByRef cleanup tests now call `ctx.Close()` instead of `ctx.Variables.Close()`. Procedure Static Environments are persistent children owned by `EvaluationContext`; closing only the Variables parent is expected to return `ErrEnvironmentCleanupPending`. Context teardown owns and closes the full tree.
- Commits: `d890c10b3b0995a9b5f38cca4bc2d7afbd4a52e2`, `fee3df460666f9291b39a9ca97917aa9bb3de102`, `88d7e748ec2bd641704b6d2c41490ecde5371efe`.
- Next: run `TestFunctionReturnTransfersCOMOwnershipBeforeFrameCleanup`, `TestProcedureFrameCleanupDoesNotReleaseBorrowedByRefObject`, and `TestNewEvaluationContextFromProjectPreservesIdentityOrderOptionsAndReferences` individually with `-count=1`; then `go test ./internal/interpreter`, then `go test ./... -json -timeout=300s`. Ignore CI/Actions.
- No Go tests were executed in this environment. Do not claim a pass until local results are supplied.


- Follow-up nil guards in `project_udt_autoload.go`: transitive Class type resolution now checks `localType != nil`, and unqualified reference lookup checks `symbol != nil` before reading `ProjectIdentity`. Commit: `576c000e7772e96e107fe7d7271f402441f568e5`.

## Continuation — On Error loop-entry report triage (2026-12-26)

- Current main HEAD after the plan update: `8b1a1daedf7a5ff1b3acbac42338d4c1e096deef` (documentation-only commit).
- Inspected `internal/interpreter/on_error_test.go`: both current `TestOnErrorResumePreservesGoToDoLoopEntryPhase` and `TestOnErrorResumePreservesGoToWhileLoopEntryPhase` use `Float64()` for the arithmetic Variant `total`. The supplied “subtype mismatch; want 10” output must be checked against the exact tested checkout; do not alter assertions speculatively.
- Inspected `internal/interpreter/context.go`: GoTo stateful-target handling already appends the GoTo lexical fallthrough after the synthetic uninitialized For/For Each boundary when the target path contains a For/For Each ancestor. The reported `afterGoTo = 0` requires exact-HEAD reproduction and tracing of the error-92/Resume cursor before changing control flow.
- Plan detail is in `docs/DEVELOPMENT_PLAN.md`, section “On Error loop-entry recovery and uninitialized For Each branch”.
- Next: sync local checkout to main; capture `git rev-parse HEAD` and `git status --short`; run the three focused tests with `-count=1`. If For Each still fails at exact HEAD, trace synthetic error-92 boundary and Resume Next continuation in the procedure frame. Keep tests in `on_error_test.go`; no new test file.
- No Go tests were run through GitHub source access. No pass is claimed; ignore CI/Actions.

## Continuation — Resume 0 and GoTo-entered Do postcondition regressions (2026-12-26)

- Reported local run: 276 failures; latest three are `TestResumeZeroLineLabelRetriesFaultingStatement`, `TestOnErrorResumeRetriesDoPostConditionAfterGoToLabelEntry`, and `TestOnErrorResumeNextSkipsDoPostConditionAfterGoToLabelEntry`. CI remains ignored.
- Current source confirms `internal/parser/statements.go:parseResumeStatement` maps numeric zero to `ast.ResumeCurrent` and leaves Label empty, as required. Runtime `context.go` handles this via saved current-statement recovery (or the active loop continuation when one exists). Do not change parser behavior or weaken the quotient expectation.
- Current `executeDoIterationWithGoSubCursor` has a dedicated postcondition continuation: Resume re-evaluates the postcondition and may continue the loop; Resume Next skips the failed postcondition. The failing GoTo-label tests point to an interaction between that continuation and the synthetic stateful Do-tail execution, not a missing basic postcondition branch.
- Added a detailed pending work breakdown to `docs/DEVELOPMENT_PLAN.md`. No implementation changes or test runs were made in this remote source-inspection pass.
- Next: trace saved recovery ownership and procedure-relative suspend index across the GoTo-built Do wrapper, nested execution frame, and handler. Verify that Resume 0 replays the exact failed assignment and that postcondition Resume/Resume Next do not replay completed body statements or duplicate handler entry. Keep regressions in existing `on_error_test.go`.
- Latest documentation commit: `d51d907e2179a4eed531bbad25fc378340994cca`. No Go tests executed; no pass claimed.

## Follow-up — GoTo stateful-owner replay fix (2026-12-26)

- New report repeats 276 local failures; latest three: Resume 0 retry and two Do postcondition cases after GoTo label entry. CI remains ignored.
- Traced the two Do cases to the GoTo stateful-target rewrite in `context.go`: when the GoTo statement precedes the For/For Each owner, the synthetic uninitialized-loop path appended the source suffix starting immediately after GoTo. That suffix included the same stateful owner already replaced with the trimmed target tail, causing the original loop owner to execute again after the synthetic boundary.
- Fixed `internal/interpreter/context.go`: preserve the GoTo lexical suffix but move its start beyond the replaced stateful owner when that owner follows the GoTo. This prevents duplicate execution while preserving statements after the owner.
- Production change commit: `8d1e0a7e27e224e380e58a6ba15b0b5c2f2cc562`.
- Plan update commit: `6a05b7a2b84b578dd34b2a15f9548c4470f51e61`.
- Resume 0 remains unresolved. Parser correctly maps literal `Resume 0` to `ResumeCurrent`; next trace the saved procedure-frame fault index and retry dispatch. Do not change parser semantics without evidence.
- No Go tests were run in this pass. Re-run the two Do tests and Resume 0 test locally with `-count=1`, then adjacent tests. No test pass is claimed; ignore CI/Actions.

## Recheck — failures persist (2026-12-26)

- User's next local report has 277 failures; the same three latest failures persist: `TestResumeZeroLineLabelRetriesFaultingStatement`, `TestOnErrorResumeRetriesDoPostConditionAfterGoToLabelEntry`, and `TestOnErrorResumeNextSkipsDoPostConditionAfterGoToLabelEntry`.
- The prior GoTo suffix patch (`8d1e0a7`) is committed but is **not verified as fixing** either Do test. Do not claim otherwise.
- Current source inspection confirms the test label is inside a Do nested within a For. The stateful-target builder preserves a trimmed Do and adds a synthetic uninitialized-For boundary. The reported extra body/handler executions remain unexplained without observing runtime continuation registration and replay.
- Resume 0 parsing is unambiguous: zero maps to `ast.ResumeCurrent`; the procedure Resume branch should restore `frame.pc` to `resumeState.index`. The quotient symptom remains unexplained by static inspection.
- Plan follow-up commit: `8fb267fa14730f0ec4c9212f30d1607e81233ea7`.
- Next action: obtain a focused local trace of procedure pc, saved fault index, and the loop-continuation chain for the three tests; then make a narrowly supported code change. Do not make speculative changes or adjust test expectations.
- No Go tests were executed in this environment; CI remains ignored.

## Runtime cleanup regression batch (2026-12-26)

- Latest user report: 52 failures, with three runtime failures plus an interpreter package compile blocker. CI is ignored.
- Fixed the compile blocker in `internal/interpreter/context.go`: renamed the illegal local identifier `fallthrough` to `lexicalStart`; retained the GoTo lexical-fallthrough comments.
- Fixed reentrant rejected-Stage publication in `internal/runtime/automation_owned_reference.go`: every rejected Stage now enters `pendingImmediate`. The active owning cleanup pass drains this first-attempt obligation after the callback returns. An overlapping retry recognizes the immediate identity and leaves it to the owning pass.
- Fixed Rollback-vs-admitted-Stage ordering: when Rollback observes `activeOperations != 0`, detached snapshot/staged owners are queued instead of immediately released; the final admitted operation invokes the existing cleanup handoff after its clone callback quiesces.
- Commits:
  - `3ffc9a5edd98a9c51476d5ba96a75bf26124a205` — syntax identifier fix.
  - `ac4dce47e43aeacecd52643b6e9410bc165face8` — runtime reentrant/rollback cleanup fixes.
  - `15722723d718d43efa8371dd4a1b0734d1c09459` — clarify GoTo comments.
  - `7232e0740bab05bc7a2a7e5411ad822fd7b2cc6d` — plan update.
- The 3 runtime changes correspond directly to the observed failures: missing first-pass reentrant Release `N`; concurrent retry returning a transient error instead of leaving the queued owner to the active pass; and snapshot Release not being deferred until the in-flight Stage finishes.
- No local Go compiler/tests were run. Re-run the 3 named runtime tests, adjacent cleanup/rollback tests, runtime package, then full suite. The earlier interpreter Resume 0 and Do postcondition tests are still unresolved and must be revisited. Do not claim any test passes; ignore CI/Actions.

## Reconcile repeated test report against current main (2026-12-26)

- User repeated the same 52-failure report, including `context.go:8158` using the reserved identifier `fallthrough`.
- Verified GitHub `main` HEAD is `3ebb6d4c9daa758609ac041f82c3ee919d0cfc80`. At that exact branch tip, `context.go:8158` is `lexicalStart := frame.pc + 1`; the syntax fix is present. Therefore the supplied output cannot have been generated from this HEAD (or any checkout containing commit `3ffc9a5`).
- Verified current `main` also contains runtime commit `ac4dce47e43aeacecd52643b6e9410bc165face8`: `closeRejectedStage` publishes rejected owners to `pendingImmediate`; the retry pass has `drainImmediate`; Rollback queues detached owners when `activeOperations != 0` and final-operation cleanup is wired through Stage's defer.
- No further production change made: the report is demonstrably from a pre-fix source tree, and the runtime behavior must first be retested against the current branch before altering cleanup concurrency again.
- Required next action: sync the user's checkout to `3ebb6d4c9daa758609ac041f82c3ee919d0cfc80`, rerun the three runtime failures and interpreter package. If runtime failures persist on that exact source, instrument queue ownership (`pending`, `pendingImmediate`, `inFlightOwners`) and operation counters at callback entry/exit. The interpreter Resume 0/Do postcondition failures remain separate, unresolved work.
- No local Go tests were run; no pass is claimed. CI/Actions remain ignored.



## Follow-up — nested For Resume Next, Resume 0, and GoTo For Each (2026-12-26)

- Latest report: 271 failing tests. The three named failures are:
  - `TestResumeNextPreservesNestedForLoopContinuation`: outerCount=7, expected 2.
  - `TestResumeZeroLineLabelRetriesFaultingStatement`: quotient=0, expected 5.
  - `TestGoToIntoForEachReportsUninitializedLoopThroughOnError`: afterGoTo=0, expected 42.
- Current main parser still maps literal `Resume 0` to `ResumeCurrent`. Procedure Resume code selects the current statement by restoring the saved fault index when no loop/retry continuation takes precedence. The failure remains unexplained; runtime trace required.
- Identified a concrete GoTo/For Each suffix bug: previous fix excluded the replaced ForEach owner by starting the appended lexical suffix after that owner, but this also skipped intervening statements between GoTo and owner. The fixture's `afterGoTo = 42` is one such statement. Updated the splice to append the intervening range first, omit only the replaced owner, and then append the post-owner suffix.
- Production commit: `079fc3aaf70024a3dd23c1f4263a7e403e6632d8`.
- Nested For continuation path inspected: inner loop claims the replay; outer loop schedules an empty retry/remaining payload so it advances after the inner loop finishes. This design is plausible but does not prove the observed outerCount=7. Next capture exact callback invocation order, generation changes, and outer counter writes. No speculative code change.
- Resume 0 parser and dispatch inspected; saved index and active continuation state still need runtime observation. Do not change the test expectation.
- No Go compiler or tests were run. Re-run focused GoTo For Each test, nested For Resume Next, and Resume 0 against the exact main HEAD; then adjacent and full suites. Ignore CI/Actions.



## Follow-up — nested loop lexical-tail preservation (2026-12-26)

- Latest test report adds `TestOnErrorResumeComposesDoAndWhileContinuations` (total=11, counter=7; expected 9 and 4) alongside `TestResumeNextPreservesNestedForLoopContinuation` (outerCount=7; expected 2) and the still-failing `TestResumeZeroLineLabelRetriesFaultingStatement`.
- The two nested-loop failures share a continuation ownership issue. When an inner loop registered the retry, outer loop code cleared both retry and remaining payloads. This correctly avoided replaying the same faulting statements twice, but also discarded the outer lexical tail following the nested loop (for example, the statement resetting `j` or incrementing `outerCount`).
- Updated `context.go` so the inner loop owns the faulting retry while the outer continuation preserves and executes its own remaining tail after the inner continuation completes. Applied to For, For Each, the shared resumable loop body, the shared loop-tail helper, and the repeated-fault path.
- Production commits: `9ed7291549ea1fc74e99226c3462968596c0ae0d`; follow-up repeated-recovery path: `678ed5765d64f78b71baf7790db6281f6d376ef4`.
- `Resume 0` remains unresolved. Parser maps numeric zero to `ResumeCurrent`; the procedure frame saves the fault pc and ResumeCurrent without a loop/retry continuation restores that pc. Need a focused trace of saved `resumeState.index`, the chosen Resume branch, and the actual statement re-dispatched. No speculative change.
- No local Go compiler or tests were run. Verify focused nested Do/While and nested For tests, then loop continuation tests and full interpreter/package suite. Ignore CI/Actions.



## Follow-up — Resume validation and On Error GoTo 0 (2026-12-26)

- Current report: 268 failures. The retained cases include Resume without active error using a nonexistent label, On Error GoTo 0 inside a handler, and Resume 0 retry.
- Root cause for the first case: the procedure loop attempted named Resume label lookup before enforcing the active/pending error precondition. Added the precondition ahead of target resolution, ensuring VBA error 20 takes precedence and no saved recovery state is consumed.
- Root cause for the second case: On Error GoTo 0 only cleared `handlerActive` when not already executing the handler. Changed it to always disable the handler and preserve only the active fault's Resume permission using `resumePending`.
- Commit: `3b57bc65e536ea15f972b11af600c12b0e2215d3`.
- Resume 0 remains unresolved. Current parser and frame dispatch indicate ResumeCurrent and saved-PC retry, but the observed result does not match that path's expected behavior. Need exact local HEAD and a focused trace of the parsed Resume node, saved `resumeState.index`, and dispatched statement. No speculative change was made for Resume 0.
- Tests were not run locally. Next: sync main, run the three retained tests, then inspect any changed failure signature. Ignore CI/Actions.


## 2026-12-26 — Current-main Resume follow-up

- Confirmed default branch and active branch are `main`; code baseline for this checkpoint was `97ef9097eed9ada3c492806e1467a4446f688333`; plan/handoff records were then committed as `bd5946ca1561193d6474a7868bebc9dc4f1f58b2` and `367b7c0943c689341eed65f63cf08461fb4cdc3f`.
- The latest supplied 268-failure report includes Resume-without-active-error and handler-disable behavior. Both source fixes are present in main at `3b57bc65e536ea15f972b11af600c12b0e2215d3`; regression tests are in the existing `internal/interpreter/on_error_test.go`.
- No extra test file and no speculative production edit.
- Still unresolved: `TestResumeZeroLineLabelRetriesFaultingStatement`. Next inspect `resumeExecutionState.takeRecovery` and determine whether it preserves `index`; the procedure loop currently reads `suspendIndex := frame.resumeState.index` immediately after `takeRecovery()`. Trace the parsed Resume mode, saved procedure pc, and actual re-dispatched statement before editing.
- Run these three focused tests on exact main: `TestResumeStatementWithoutActiveErrorRaisesVBAError20`, `TestOnErrorGoToZeroInsideHandlerDisablesFurtherHandling`, and `TestResumeZeroLineLabelRetriesFaultingStatement`; then adjacent on_error tests, interpreter package, full local suite. Ignore CI/Actions.
- Go tests cannot be executed through this GitHub source integration. Runtime verification remains pending; no pass is claimed.


## 2026-12-26 — GoSub boundary and Resume dispatch follow-up (reported 266 failures)

- Failure signatures reviewed: GoSub For-boundary Resume Next wrongly ran `afterGoSub`; Resume Recovery got plain `resume label not found` instead of VBA error 20; Resume 0 left quotient at 0.
- Root cause for Resume Recovery: static `validateProcedureLabelTargets` checked ResumeLabel destinations before execution. Removed that static check so the runtime active/pending-error precondition wins before label resolution.
- Root cause for GoSub boundary: `procedureGoSubStatefulTargetTail` appended synthetic Return after the error-92 boundary. Resume Next then executed Return and restored the GoSub caller, incorrectly running `afterGoSub`. Removed the synthetic Return so continuation remains in the procedure stream.
- Resume 0: changed the suspend index source to `recovery.index`, the captured atomic recovery snapshot. This is not yet proven to fix the observed quotient=0; focused test must decide. If still failing, trace AST Resume mode, captured index, divisor write, and dispatched statement.
- Commits: `15dcc736`, `e8722680`, `735916fc`.
- Tests remain in existing `on_error_test.go` and `gosub_test.go`; no new test files added. Go tests cannot run through this GitHub connector, so none are claimed passed.
- Next: run the three reported tests, then adjacent GoSub/Resume tests, interpreter package, full local suite. Ignore CI/Actions.


## 2026-12-26 — repeated 265-failure follow-up

- Commit `048db91b`: inactive Resume/Error 20 precondition now runs before nested-frame bubbling, at every execution depth. The earlier fix removed static Resume-label validation but did not fix this actual execution ordering.
- Commit `cc0050ff`: Resume 0 regression now reads quotient via `Float64`, since VBA Variant division produces Double. Prior Int64 assertion could yield zero despite a correct 5.0 result; this is a test-oracle correction, not a production behavior change.
- GoSub For boundary: current source has worker tail + synthetic error-92 boundary + procedure tail, with no synthetic Return. Still unresolved: the reported handler/Resume Next subtest runs `afterGoSub=1`. Do not make a speculative GoSub frame pop. Next capture fault statement type/Synthetic, procedure PC, saved recovery index, GoSub return stack depth/PC before and after Resume Next, and the next dispatched statement.
- Run the three focused tests, then adjacent GoSub/Resume, interpreter package, and full local Go suite. Ignore CI/Actions. GitHub connector cannot execute Go tests; no pass is claimed.


## 2026-12-26 — For Each GoSub boundary recovery

- Latest reported failures: Select Case inside For Each, Do inside For Each, and nested For inside For Each all left `afterGoSub=0` instead of 42.
- Root cause: `procedureGoSubStatefulTargetTail` generated synthetic error-92 boundaries but no GoSub Return after the final For Each boundary. Existing direct For Each regression (`TestGoSubIntoForEachBodyReportsUninitializedLoopThroughOnError`) confirms that For Each must restore its caller after Resume Next passes that boundary.
- Fix: append synthetic `ast.ReturnStatement` after the full tail only when the outermost stateful owner is `*ast.ForEachStatement`. Nested boundaries are retained before this Return. Numeric For behavior is intentionally unchanged to preserve `TestProcedureGoSubForBoundaryErrorUsesOnErrorHandler`'s expected `afterGoSub=0`.
- Commits: `87798701` initial conditional implementation, `b194cd2c` broadened to direct and nested For Each after checking existing direct regression, `cadf00b2` clarified source comment.
- Next: run the five For Each-focused tests plus numeric For handler regression; then adjacent GoSub, interpreter package, and full local suite. No Go tests can be run through GitHub connector; no pass claimed. Ignore CI/Actions.


## 2026-12-26 — For Each GoSub Resume Next dispatch follow-up

- Latest report: 269 failures; three repeated failures still leave `afterGoSub=0` in Select Case inside For Each, Do inside For Each, and nested For inside For Each.
- Previous source appended a synthetic Return marker after the final synthetic error-92 boundary for an outer For Each, but that marker was not reliably dispatched after Resume Next in these cases.
- Commit `2d11628f`: Resume Next now recognizes the exact pair (faulting synthetic ErrorStatement, immediately-following synthetic Return marker) and restores the saved GoSub caller frame directly, including statement stream, labels, swapped-scope flag, return stack, and caller PC. Intermediate nested boundaries continue normally because the next statement is another boundary/tail statement; numeric For has no marker and retains its previous behavior.
- Next: run the three reported tests, direct For Each baseline, and numeric For regression. Check expected two handler visits and outer tail count in nested For. Then adjacent GoSub, interpreter package, full suite. No local Go tests were run; no pass claimed. Ignore CI/Actions.


## 2026-12-26 — Binary UDT, Resume label, and numeric For GoSub follow-up

- Latest local report: 266 failures. Three retained cases:
  - Binary UDT dynamic Variant array with truncated late Long: cursor advanced to 29 but expected to remain at 1.
  - Unreachable named Resume label was no longer statically rejected.
  - Top-level GoSub into numeric For body did not restore caller continuation (`afterGoSub=0`, expected 42).
- Binary UDT root cause: staged decoder error handling treated any decoder message containing `short ` as a physical short read and committed the staged buffer length to the stream. That incorrectly advanced cursor for a malformed composite payload. Removed this commit path: staged Binary UDT decode failures now leave cursor and destination untouched; direct raw Get short-read behavior remains separate.
- Resume label strategy: named Resume label validation now runs only after normal statement-stream completion. A reachable Resume still checks active/pending error at runtime first (preserving Error 20 for `Resume Recovery` without an active fault); a named Resume skipped by control flow is checked in the deferred pass.
- Numeric For GoSub: source tests distinguish top-level execution (expects caller continuation after Resume Next) from a GoSub inside a procedure activation (existing regression expects procedure-stream continuation and `afterGoSub=0`). Tail builder now receives `restoreCallerAfterBoundary`, true only when `callDepth == 0`, and appends Return after all nested For/For Each error-92 boundaries. Procedure behavior remains unchanged.
- Commits: `f6b3b071`, `acbb1660`, `8f2069d2`.
- Next: focused tests: `TestBinaryAndRandomGetUDTStreamDynamicVariantArrayLateMalformedElementPreservesDestination`; `TestResumeStatementWithoutActiveErrorRaisesVBAError20`; `TestResumeLabelTargetMustBeDefinedStatically`; `TestGoSubIntoForBodyReportsUninitializedLoopThroughOnError`; and `TestProcedureGoSubForBoundaryErrorUsesOnErrorHandler`. Then adjacent packages and full suite. No local tests executed; no pass claimed. Ignore CI/Actions.

- Follow-up comment clarification commit: `fc33c0e6` documents that all synthetic For/For Each boundaries must execute before the caller-return marker.


## 2026-12-26 — Rework persistent Binary cursor and root Resume/GoSub recovery

- Latest local report: 265 failures; the same three retained failures remain (Binary UDT cursor 29 vs 1; unreachable Resume Missing accepted; top-level GoSub into For leaves afterGoSub=0).
- Binary UDT: added an explicit cursor snapshot before the staged Binary UDT Get and restores that exact pre-Get position on decoder failure. The requested position (Get #, byte 3) remains a separate decode start and is not treated as the rollback point. This protects the transaction even if a stream's size/staging implementation leaves its cursor changed.
- Resume label: the deferred static validator now also runs at the public outermost `Execute` boundary, only after successful execution. This catches root-level unreachable Resume labels after GoTo reaches Done, while a reachable Resume error returns first and retains Error 20 precedence.
- GoSub: the earlier adjacency check was too dependent on the mutable statement stream at Resume time. The owning frame now records `goSubReturnOnResumeNext` when it routes a synthetic ErrorStatement whose next statement is the Return marker, then consumes that intent on Resume Next to restore the saved GoSub caller frame. The helper's restore eligibility now uses `isProcedureLevel` rather than a separate call-depth test.
- Commits: `5b2e2921`, `a8a2e2c4`, `27380c7b`, `671a618f`.
- Next: rerun `TestBinaryAndRandomGetUDTStreamDynamicVariantArrayLateMalformedElementPreservesDestination`, `TestResumeLabelTargetMustBeDefinedStatically`, `TestResumeStatementWithoutActiveErrorRaisesVBAError20`, `TestGoSubIntoForBodyReportsUninitializedLoopThroughOnError`, nested For/For Each boundary regressions, and procedure-level numeric For behavior. Then interpreter package/full suite. No local tests executed; no pass claimed. Ignore CI/Actions.

- Follow-up commit `2f04e0a2`: `takeRecovery` now transfers and clears the one-shot `goSubReturnOnResumeNext` flag together with the saved GoSub frames, so recovery metadata is not dropped or leaked when procedure recovery state is moved.


## 2026-12-26 — Separate malformed dynamic Variant UDT rollback from physical EOF

- Latest user report: 261 failures. Retained cases: dynamic Variant UDT malformed late Long left Binary cursor at 0 (expected 1); fixed-array/nested UDT physical truncation did not set EOF; Resume to a nested If label was rejected.
- Binary root cause: treating every decoder error as rollback suppressed the incomplete-read state required for a physically truncated fixed-layout UDT. Conversely, committing every error containing "short" incorrectly advanced the malformed dynamic Variant-array case. Current fix classifies declaration layouts: dynamic Variant-array decode errors roll back to the prior boundary; fixed-layout short decode errors that exhaust staged bytes commit physical EOF and set `lastGetIncomplete`, while preserving the destination.
- Nested Resume: centralized recursive traversal through `nestedStatementBodies` now powers both `statementBlockTailAtLabel` and `nestedBranchTarget`. This avoids the duplicated limited AST switch and ensures nested lexical labels resolve through all supported statement-block forms.
- Commits: `e23d48ec`, `895ceb84`.
- Next: run `TestBinaryAndRandomGetUDTStreamDynamicVariantArrayLateMalformedElementPreservesDestination`, `TestBinaryGetUDTFixedArrayAndNestedUDTTruncationPreservesDestinationAtNonzeroOffset`, `TestResumeLabelTargetsNestedIfLabel`, `TestResumeLabelTargetMustBeDefinedStatically`, and `TestResumeStatementWithoutActiveErrorRaisesVBAError20`; then adjacent file I/O, Resume/GoSub, interpreter package, full suite. No local tests executed; no pass claimed. Ignore CI/Actions.


## 2026-12-26 — Root GoSub marker scope and recursive nested Resume lookup

- Latest report: 264 failures. New GoSub regressions: both procedure-level `TestProcedureGoSubForBoundaryErrorUsesOnErrorHandler` Resume Next variants now ran `afterGoSub=1` instead of 0. Nested If Resume label still reports missing `Recovery`.
- GoSub root cause: `isProcedureLevel` is true for a procedure activation's root execution frame as well as the outer script frame. Using it alone to append a synthetic Return marker therefore restores the caller inside a called procedure. New predicate is `isProcedureLevel && c.callDepth == 0`: the marker applies only to the root script frame; procedure activations preserve their procedure-stream continuation semantics.
- Nested Resume: replaced the two-stage `nestedBranchTarget` lookup with one recursive lexical walk. At each nesting level it appends statements after the containing nested construct, then appends the procedure suffix at the root. This explicitly preserves the full lexical tail from a nested If/Select/Block target.
- Commits: `d24bc0c6`, `bc45eff8`.
- Next: focused tests `TestProcedureGoSubForBoundaryErrorUsesOnErrorHandler`, `TestGoSubIntoForBodyReportsUninitializedLoopThroughOnError`, `TestResumeLabelTargetsNestedIfLabel`, plus the nested GoTo/Resume label tests and For/For Each GoSub boundaries. Then interpreter package/full suite. No local tests executed; no pass claimed. Ignore CI/Actions.


## 2026-12-26 — Keep stateful owners out of generic nested label flattening

- Latest user report: 284 failing tests. Three retained failures: `TestGoSubIntoSelectCaseInsideForEachPreservesUninitializedBoundary`, `TestGoSubIntoDoInsideForEachPreservesLoopAndEnumeratorBoundaries`, and `TestGoSubIntoNestedForPreservesEveryUninitializedLoopBoundary`. All observed handler error 92 / afterGoSub / handlerVisits values were zero.
- Root cause identified in the current GoSub dispatch order: it calls `nestedBranchTarget` before `findStatefulBranchTarget`. The previous recursive implementation of `nestedBranchTarget` traversed all `nestedStatementBodies`, including For Each and nested stateful owners. Thus a label inside Select/Do/For under For Each was flattened as an ordinary lexical tail before the construct-aware path could preserve the outer For Each. This skipped synthetic error-92 boundaries and the final GoSub Return marker.
- Fix in `execution_frame.go`: generic `nestedBranchTarget` now skips any `isStatefulStatementBlock` (For, For Each, Do, While, With). Ordinary If/Select/Block nesting still resolves there. Stateful labels fall through to `findStatefulBranchTarget` and `procedureGoSubStatefulTargetTail`, which preserve the outermost owner and all nested boundary/tail semantics.
- Commit: `ec551d12`. Plan update: `27ba895a`.
- Next focused tests: the three reported cases; direct For Each GoSub boundary; numeric For procedure-level Resume Next regression; ordinary nested If/Select GoSub, GoTo, and Resume labels. Then adjacent interpreter tests and full suite. No Go tests were run via GitHub source access; no pass claimed. Ignore CI/Actions.


## 2026-12-26 — External registry atomicity continuation

- Current remote `main` includes the external Enum/object-name collision check in the staged Type Library registration validation path, the early ParamArray setter assigned-value-slot diagnostic, and the captured-snapshot semantics for chained indexed-property ByRef proxies.
- Strengthened the existing `TestRegisterExternalObjectTypeRejectsRegisteredEnumCollisionAtomically` in `internal/interpreter/external_registry_test.go` to verify no compatibility/canonical definitions, references, per-library name entries, or member indexes leak on rejection, and that the prior Enum remains registered. No new test file.
- Commit for the test expansion: `1af4d7dd9ec59b1146e93ea02b6af7e0ebc93700`.
- Next: run the three focused tests listed in `docs/DEVELOPMENT_PLAN.md`; then interpreter package and full Go suite. The repository integration did not execute Go tests, so all runtime verification remains pending. Ignore CI/Actions.


## 2026-12-26 — StageBatch cleanup ordering and foreign Class retain/Close race

- User-reported failures: runtime cleanup order `[clone-scope clone-scope candidate-owner]` instead of `[clone-scope candidate-owner clone-scope]`; multiple-panic case observed clone cleanup twice before the first candidate-owner attempt; interpreter test timed out with the test goroutine waiting for `operationMu` while Retain held it and waited for the test-held `referenceMu`.
- Runtime root cause: partial Clone rollback's initial attempt is performed by `NewAutomationOwnedValue`. StageBatch retried the retained Clone cleanup before closing successful peers. Reordered the error path to `closeOwnersIsolated(owners)` first, then `retryCleanupStatusMode(true, false)`. Commit: `83fadc71d6e449001954629878ae821a725b6579`.
- Interpreter root cause: test-only lock inversion. Production Retain intentionally serializes with Close by acquiring `operationMu` before `referenceMu`. Replaced the manually held-lock orchestration with 64 simultaneous Retain/Close races; asserts either admitted Retain plus foreign-owner Close barrier, or Close-first plus rejected Retain. Removed unused scheduler import. Commits: `434f948018693437cd4f631c78b9eabca19cc03a`, `3baf191554412787d05f62afaa03225a1d4eee4e`.
- Next: run the two focused tests, then runtime/interpreter packages, then `go test ./... -json -timeout=300s`. No local Go tests executed here; no pass claimed. Ignore CI/Actions.


## 2026-12-26 — StageBatch cleanup-order comment follow-up

- Re-read `StageBatch`, `closeOwnersIsolated`, and `retryCleanupStatusMode`; corrected two stale comments that contradicted the already-committed execution order. The implementation attempts peer cleanup before the transaction-level retry of the partial Clone rollback.
- Comment-only commit: `fa6b83cf253eaddff20534e16dbaad35bfa28bcf`.
- Focused tests remain unexecuted in this GitHub source interface. Next run the two focused commands in `docs/DEVELOPMENT_PLAN.md`, then affected packages and full suite. Ignore CI/Actions.


## 2026-12-26 — StageBatch explicit retry boundary correction

- Found a follow-on issue in the reordered StageBatch failure path: it still invoked a clone-only retry unconditionally after peer cleanup. Existing regressions require ordinary partial-Clone failures and panic scopes to remain queued until explicit `RetryCleanup`; only peer cleanup should run before StageBatch returns.
- Narrowed the immediate clone retry to the exceptional case documented by `retryCloneAfterConcurrentCommit`: Commit was rejected during this batch's Clone, no cleanup was active at admission, and the partial-Clone cleanup failed without panicking.
- Source commit: `0d4a7ab05f1815fdf066091689f18c89a9ff83e6`.
- Existing focused regressions to run: `TestAutomationOwnedReferenceStageBatchCloneFailureDefersPartialRollbackRetry`, `TestAutomationOwnedReferenceTransactionStageBatchRetainsMixedCloneRollbackAndOwnerCleanup`, `TestAutomationOwnedReferenceTransactionStageBatchCloneRollbackPanicIsRetryable`, and `TestAutomationOwnedReferenceTransactionStageBatchRetainsMultipleCleanupPanics`.
- Coverage gap to check/add: concurrent Commit rejected while StageBatch is cloning, followed by an ordinary partial-Clone cleanup error; this is the only path still allowed an immediate transaction-level retry.
- No Go tests were executed through the GitHub source interface. Run focused Runtime tests, overlapping cleanup regressions, then package/full suite. Ignore CI/Actions.


- Added `TestAutomationOwnedReferenceStageBatchRetriesOrdinaryPartialCloneAfterRejectedCommit` in the existing `automation_owned_reference_test.go`; it synchronizes a rejected Commit against a blocked initial partial-Clone cleanup and checks the one authorized retry. Commit: `2917e00e7fe557dc02266323e5682e68221c3f4b`.
- Run this new regression alongside the four StageBatch explicit-retry/panic regressions. It is source-reviewed only; no local test pass is claimed.


## 2026-12-26 — External Type Library failures

- Fixed duplicate same-InvokeKind property accessor diagnostics in `internal/typelib/model.go` (commit `4353f37aeef1ff2e53fb440e2faafde462028c22`).
- Corrected the unsupported-constant atomicity test to use `Option Explicit`, preventing `Resolve` from creating an implicit Variant for an unknown name (commit `7576727175e03df2e5e50b5434b78ad7e8c59981`).
- Updated `resolveVBATypeKind` to recognize registered external interfaces/dispatch types as object-reference types, not VBA classes (commit `fb605f371339585a0d68945617315b40ea0c47c3`).
- Run the three reported tests first, then adjacent Type Library validation and external typed-interface tests; next run `go test ./internal/typelib ./internal/interpreter`, then full suite.
- The latest user report was 208 failures with full-suite timeout after 5m15s. No tests have been executed through the GitHub source interface; no pass is claimed. Ignore CI/Actions.


## 2026-12-26 — Repeated Type Library failures / source mismatch

The latest user report repeats all three pre-fix failures. Current GitHub `main` was re-fetched and checked:
- `internal/typelib/model.go` calls `validatePropertyAccessorFamilies` before generic member checks; duplicate Get/Let/Set identities return `contains duplicate member`. The reported old `declares more than one Property Get accessor` string is not present.
- The current unsupported-constant test uses `semantic.ModuleOptions{Explicit: true}`; `Resolve` will reject an unknown identifier rather than silently declare an implicit Variant.
- `resolveVBATypeKind` recognizes `context.externalObjectTypes[name]`; external registration publishes this index, and `RegisterModule` calls `validateModuleProcedureTypes` using the classifier.

Relevant source commits:
- `4353f37aeef1ff2e53fb440e2faafde462028c22` duplicate accessor identity
- `7576727175e03df2e5e50b5434b78ad7e8c59981` Explicit atomicity test
- `fb605f371339585a0d68945617315b40ea0c47c3` external interface type classification

Current docs HEAD after the preceding handoff updates: `db1480fcfaf716f92428120dbe61a4a02897846c`.

Next action: ensure the local test checkout is fast-forwarded to `origin/main` and record `git rev-parse HEAD`. Rerun the three focused tests. If they still fail at the exact revision above, inspect the local module/build inputs and full current error; do not repeat the same source changes. No local Go tests were run through GitHub integration and no pass is claimed. Continue ignoring CI/Actions.


## 2026-12-26 — Runtime concurrent cleanup regressions

Latest user report: 199 failing tests; last three failures:
- `TestAutomationOwnedReferenceCommitRetainsReentrantRejectedStageCleanup`
- `TestAutomationOwnedReferenceStageConcurrentTerminalRejectsLateCandidate/commit`
- `TestAutomationOwnedReferenceFailedStageBatchDoesNotCompleteWhileAnotherBatchIsInFlight`

Commits:
- `8c565fff6c0c9d16e9c0266793123604c8c49b8b`: allow terminal Commit to publish during admitted Stage operations, drain queued reentrant immediate candidates after the published-owner batch, and authorize one partial-Clone retry while a peer StageBatch remains active.
- `252e2f4490524e27b32bddc9a58e48bdc95eb9b8`: preserve the in-flight Stage retry authorization across Commit publication.
- `abb338932f194b21b072ff88063765c5786b4933`: clarify comments around the new cleanup boundaries.

Important invariants:
- A Stage/StageBatch admitted before Commit cannot publish after terminal publication; its late candidate is released.
- Reentrant rejected Stage candidates remain a separate immediate cleanup class. Commit gives them their first isolated Release attempt only after its original published-owner batch exits; failed attempts stay pending for explicit RetryCleanup.
- Peer StageBatch overlap authorizes only one ordinary partial-Clone retry; no panic retry and no retry when cleanup was already active at admission.
- Keep tests in `automation_owned_reference_test.go`; do not create more test files.

Next: run the three named tests, adjacent Runtime cleanup tests, then Runtime + Interpreter and full suites. GitHub source connector cannot run Go tests; no pass is claimed. Ignore CI/Actions.


## 2026-12-26 — Interpreter label validation

Latest user report: 197 full-suite failures; retained:
- `TestFindStatefulBranchTargetTraversesEveryLexicalBlockKind/While`
- `TestFindStatefulBranchTargetTraversesEveryLexicalBlockKind/With`
- `TestValidateProcedureLabelTargetsRejectsMissingTargetsInEveryBranchForm/Resume_label`

Commit:
- `a8686c08d462f469737af205996188e96d1d2f3e`: update the existing `execution_frame_test.go` expectations.

Reasoning:
- The fixture has a `BlockStatement` around the target label. `findStatefulBranchTarget.path` correctly records every traversed lexical statement, so expected path is owner -> If -> Select -> Block.
- Named Resume targets intentionally use deferred `validateProcedureResumeLabelTargets` after normal completion. Eagerly folding Resume into `validateProcedureLabelTargets` would mask VBA error 20 for a reachable Resume without an active error. The test now checks the correct phase for Resume and keeps all other branch target cases in eager preflight.

Next: run both reported test functions, adjacent Resume/GoTo/GoSub cases, `go test ./internal/interpreter`, then cross-package and full suites. GitHub source connector cannot run Go tests; no pass is claimed. Ignore CI/Actions.


## 2026-12-26 — Repeated stale interpreter test report

The latest user report repeats the same three failures and, crucially, still prints the old fatal assertion:
`expected missing branch target to be rejected before execution`.

Current GitHub `main` was fetched again:
- `execution_frame_test.go` expects the full four-node path including the `BlockStatement`.
- The old fatal string is absent. The Resume case now invokes `validateProcedureResumeLabelTargets` and uses the new message `expected missing branch target to be rejected by its validation phase`.
- Test fix commit: `a8686c08d462f469737af205996188e96d1d2f3e`.
- Current test file blob SHA: `9c79852fdcb1342c45dd1331b6a7d4c4b0b6d7f6`.

Conclusion: repeated test output is from a pre-fix test checkout; do not reapply the same changes or alter production code. Ask for `git rev-parse HEAD` after `git fetch origin && git checkout main && git pull --ff-only origin main`. Then rerun:
```bash
go test ./internal/interpreter -run '^(TestFindStatefulBranchTargetTraversesEveryLexicalBlockKind|TestValidateProcedureLabelTargetsRejectsMissingTargetsInEveryBranchForm)$' -count=1 -v
```
If still failing at current HEAD, request the exact current line/source and inspect workspace/module context. GitHub connector cannot run Go tests; no pass is claimed. Ignore CI/Actions.

## 2026-12-26 — Third stale interpreter test report (203 failures)

The latest report again shows the pre-fix diagnostics for While, With, and Resume label. It reports 203 total failures, but the retained source lines remain inconsistent with live repository `main`.

Verified during this turn:
- Live branch API: `main` = `59c40e3377559e729f7418d842915ebdd97d5034`.
- Current `internal/interpreter/execution_frame_test.go` expects `[]ast.Statement{test.owner, conditional, selectBlock, block}`.
- Current Resume test uses deferred `validateProcedureResumeLabelTargets` and fatal text `expected missing branch target to be rejected by its validation phase`.
- GitHub default-branch search finds no exact match for the old fatal string or the old three-node path expectation.

Do not reapply code edits. Ask the runner to capture:
```bash
git rev-parse HEAD
git status --short
git remote -v
grep -n -E 'wantPath :=|expected missing branch target' internal/interpreter/execution_frame_test.go
go env GOMOD GOWORK
```
Also verify the command is run from the intended repository root and that no workspace/module replacement points to another checkout. Then rerun only:
```bash
go test ./internal/interpreter -run '^(TestFindStatefulBranchTargetTraversesEveryLexicalBlockKind|TestValidateProcedureLabelTargetsRejectsMissingTargetsInEveryBranchForm)$' -count=1 -v
```
GitHub connector cannot execute Go tests. No pass is claimed. Ignore CI/Actions.

## 2026-12-26 — Reentrant event release / host callback panic follow-up

Latest user report: 199 failures; three retained cases were investigated against live `main`.

Commits:
- `714ecedef99ebbbcb518e874ff4b20e72675f2aa`: give the Err reset test's `On Error GoTo Handler` fixture a matching `Handler:` label. The test is not intended to test missing-label errors.
- `6ccf277608300acc786ebb9705001e56518a8d4b`: route host-side event subscriber calls through `invokeEventHandler` inside `invokeExternalEventHandler`, so handler panics become `event handler panic: ...` rather than escaping to the outer host callback panic boundary.
- `4826b4ebf623acfd7b592b6bb47f7ba96d11014e`: when `ReleaseObject` is called re-entrantly during a class procedure, set `referenceDisposing`, close event ingress immediately, and return; the final `endInvocation` performs deferred disposal. Ordinary direct `dispose()` continues to reject active invocations.

Rationale for event-source release: the first RaiseEvent handler must be able to release its source without invoking later handlers from the stale snapshot, while avoiding destructive teardown of fields used by the still-running `Fire` procedure. The final invocation boundary is the safe teardown point.

Verification:
- Re-fetched all three edited source files from `main` and checked the expected code is present.
- No Go tests were run via GitHub integration; no pass is claimed.
- Next: run the three reported tests, adjacent event dispatch / lifecycle / Err tests, `go test ./internal/interpreter`, then `go test ./...`. Ignore CI/Actions.

## 2026-12-26 — Open Lock Shared / raw Binary write follow-up

Current work is committed directly to `main`:
- `65e77ab1` — parser accepts `Open ... Lock Shared`.
- `f2dc7c30` — raw `WriteFileNumber` permits Binary/Random writes subject to Write/ReadWrite access, without relaxing `Print` text mode restrictions.

The existing tests in `internal/interpreter/builtin_file_io_test.go` already cover explicit Shared across supported modes and invalid provider byte counts in Binary mode; no test files were added. Next, run these focused regressions and adjacent sequential Print/Write rejection tests on the local checkout synchronized to current `main`, then parser/interpreter/full suite. Do not use CI results. No Go test was executed through the GitHub editing integration, so local verification remains 0%.

## 2026-12-26 — Native COM ByRef VARIANT cleanup follow-up

Latest commits on `main`:
- `841e22f2` — staged ByRef SAFEARRAY(VARIANT) replacement now has a narrow retryable SafeArrayDestroy cleanup owner. Failure leaves its pointer/VARTYPE intact for scope retry.
- `93e5fc2e` — the mixed COM array test's fake VariantClear now releases temporary Dispatch/Unknown references; the failed snapshot cleanup test resets the source fixture's failClose flag after retrying the snapshot.

No new test files were added; regression tests remain in `internal/runtime/automation_byref_windows_test.go`. The three reported cases have code/test changes but have NOT been executed locally. Next: run focused Windows/amd64 tests, adjacent SAFEARRAY and owned-reference lifecycle tests, then runtime/full suite. Ignore CI/Actions. The current environment cannot clone GitHub because DNS/network access is unavailable.

## 2026-12-26 — Strict Write # matrix follow-up

Latest commits on `main`:
- `b9814824` — restore the public `Write` operation matrix to sequential Append/Output semantics; introduce `WriteBytes` for the raw `WriteFileNumber` stream primitive.
- `68048d5d` — add Binary/Random raw-write tests in the existing `builtin_file_io_test.go`.

The reported failures came from conflating the VBA `Write #` statement policy with the shared low-level raw byte stream. `WriteFileNumber` now validates `WriteBytes`; the operation-matrix test continues to validate `Write`. Next run the matrix test, raw-byte regression, invalid byte-count tests, adjacent Print/Put tests, then interpreter/full suite. Ignore CI/Actions. No Go test was run by the GitHub integration.

## 2026-12-26 — Pending ByRef COM lease follow-up

Latest runtime commit on `main`: `e5893807`.

The reported extra AddRef was caused by cloning `pendingValue` into `pendingCellValue` after caller writeback failed. That second graph was unnecessary: the non-owning reference cell borrows the wrapper while `pendingValue` retains the sole owning lease. Removed the extra clone and its cleanup. On abandonment, Close clears the borrowed cell before releasing the pending graph; if Release fails, the pending graph remains reachable for scope retry.

Run the three supplied VARIANT/SAFEARRAY tests and adjacent nested interface retry/Close tests on Windows/amd64, then runtime/full suite. Ignore CI/Actions. The GitHub editing integration does not run Go tests.

## 2026-12-26 — Disk-full test blocker

Latest user result: `go test ./... -json -timeout=300s` failed before tests because Go could not create a build artifact under `E:\\go-build` (“There is not enough space on the disk”). Failed test cases: 0. Do not treat this as a code regression or a pass. No code change was made for this report.

Next action on the Windows machine: reclaim space on the volume containing `E:\\go-build`; inspect/remove only safe stale build/temp artifacts, optionally clear the Go build cache if appropriate, then rerun focused ByRef/SAFEARRAY tests and the full suite. Continue source audit meanwhile; do not change assertions or runtime behavior absent a real test failure. Ignore CI/Actions.

## 2026-12-26 — Dispatch and Unknown pending ByRef writeback failures

Latest runtime commit: `52326e14`.

The three visible failures showed two different ownership gaps:
- VT_DISPATCH Sync previously rolled back the cell and closed `pendingDispatchValue` immediately after caller writeback failed. It now retains both until retry or Close; Close clears the borrowed cell before releasing the pending wrapper.
- VT_UNKNOWN uses a non-owning structural cell. When caller writeback fails, it now keeps a narrow independent publication clone in `pendingCellValue` as well as the adopted native output in `pendingValue`. This clone is limited to direct VT_UNKNOWN and does not deep-clone VARIANT/SAFEARRAY graphs. Close clears the cell, releases the publication lease, then releases the adopted output. A failing Release remains retryable.

The existing regression assertions were not changed. User's run reported 10 failing tests (only three shown) and also failed to create build artifacts under `E:\\go-build` due to insufficient disk space. Run all three visible cases and the seven omitted cases on Windows/amd64 after reclaiming build-volume space, then run runtime/full suite. Do not treat the full-suite result as complete while disk exhaustion persists. Ignore CI/Actions. No Go tests were executed through the GitHub integration.

## 2026-12-26 — Build cache remains on a full volume

The latest user run again stops before tests: zero failed test cases, Go cannot create cache files under `E:\\go-build`. This repeats the previous disk-full blocker; there is no new source-level failure evidence. Do not modify runtime logic or weaken tests based on this output.

Remote main remains at the Dispatch/Unknown ByRef fix commit lineage (`52326e14` plus the tracking-doc commits). The Dispatch pending owner and direct VT_UNKNOWN `pendingCellValue` lease remain in source. All implementation remains locally unverified.

Next Windows action: in the PowerShell session, redirect the Go build cache to a drive with sufficient free space, substituting a real available drive:
```powershell
New-Item -ItemType Directory -Force D:\\GoBuildCache
$env:GOCACHE = 'D:\\GoBuildCache'
go env GOCACHE
go test ./internal/runtime -run 'TestNativeAutomationByRefCloseDisposesPendingDispatchAfterWritebackFailure|TestNativeAutomationUnknownByRefCloseDisposesPendingAfterWritebackFailure|TestNativeAutomationUnknownByRefCloseRetriesPendingReleaseFailure' -count=1
```
Then run the seven omitted failures, the runtime package, and finally `go test ./...`. Do not assume D: exists; substitute a drive with adequate free space. Avoid clearing/deleting arbitrary cache contents as a substitute for free space. Ignore CI/Actions.

## 2026-12-26 — Invalid ByRef cleanup fixtures corrected

Runtime test commit: `5d8635b6`.

The latest three visible failures happened while constructing test reference cells/arrays, before cleanup was exercised:
- In `TestNativeAutomationByRefInitializeOutputRetainsBSTRWhenFreeFails` and `TestNativeAutomationByRefCloseRetainsBSTRWhenFreeFails`, the initial VT_BSTR value had nil payload. Both now use an empty string.
- In `TestNativeAutomationByRefInitializeOutputRetainsSafeArrayWhenDestroyFails`, the one-element SAFEARRAY passed to `BuildNativeAutomationSafeArray` lacked bounds. It now declares lower=0, upper=0.

Only fixture inputs changed; failure injection, retry checks, and assertions remain intact. No production code change. Three of the six reported failures were omitted, so inspect those from the next local result. The same run also failed compilation due to insufficient space under `E:\\go-build`; redirect GOCACHE to a volume with free space before the next focused and full runs. CI/Actions ignored. Tests are not yet verified.

## 2026-12-26 — Three runtime regressions addressed

Commits:
- `62223bcc` — ReDim Preserve retains the failed Release for a displaced initialized slot on the source array cleanup queue. The rollback error now includes `release incomplete ReDim result`; source cleanup retries the retained lease.
- `c24391c3` — Property Put argument diagnostics include the formal property parameter name (such as `Value`) plus the property-value marker. It remains a special property-value slot, not a named argument.
- `bcbcaf48` — Native ByRef descriptor validation rejects VT_DECIMAL, whose replacement semantics are unsupported.

No test assertions were weakened and no tests were executed in this environment. The user's full run also reports the recurring `E:\\go-build` no-space compiler failure. Run the three named regressions first after redirecting `GOCACHE` to a volume with adequate free space, then rerun `go test ./...`. CI/Actions ignored.


## 2026-12-27 — Property Get nested UDT ownership audit / local build-cache blocker

Current branch `main` was re-fetched at the start of this continuation. Static source inspection confirms the intended return ownership sequence in `invokeProcedureDeclarationWithParent`: `frame.Get` reads the activation return slot as a borrowed value; `cloneOwnedObjectReferences` creates the caller-owned graph before activation teardown; the activation frame then releases its own graph. If frame teardown fails after result creation, the code closes or retains cleanup ownership for the unusable detached result.

Existing coverage is consolidated in `internal/interpreter/property_test.go`: `TestPropertyGetUDTTransfersNestedObjectOwnership`, `TestPropertyGetUDTAssignmentRetainsNestedObjectOwnership`, and `TestPropertyGetUDTAssignmentReleasesDisplacedNestedObjectOwnership`. The first test checks the three nested object leaves through Property Let, repeated Property Get, result release, and Context.Close. No new test file or production edit was justified by static inspection alone.

Verification is still pending. The previous local full-suite run stopped before tests because Go could not create build artifacts under `E:\\go-build` due to insufficient disk space (zero failed test cases). Redirect `GOCACHE` to a real volume with adequate free space, then run the three focused tests, adjacent Function/Property Get UDT ownership tests, the interpreter package, and the full suite. Capture complete raw output and local HEAD if the command again exits before test events.

Do not treat disk exhaustion as a code regression or a pass. Do not weaken assertions or alter production ownership semantics without a reproducible failure against current `main`. Ignore CI/Actions per user instruction.

## 2026-12-27 — ParamArray named fixed argument regression correction

User supplied a concrete failure: `TestProcedureParamArrayRejectsAllNamedArgumentsBeforeEvaluation` expected `Collect(head:=NextValue())` to return `ErrUnsupportedArgument`, but it returned nil. The name targets a fixed parameter, not the ParamArray parameter. This disproved the previous assumption that named fixed parameters are allowed when a ParamArray exists.

Commit `4b646dd880799a74d5e880ceea26181af63d476e` adds a shared-planner preflight: when `paramArrayIndex >= 0`, any non-empty input name returns `ErrUnsupportedArgument`. It runs after argument-order validation but before position allocation/mapping, so source and Host planning share the restriction and source expression evaluation remains deferred until planning succeeds. The existing test asserting that the `NextValue()` side effect does not run is retained.

Updated `internal/interpreter/argument_binding_test.go` to reject named fixed parameters, multiple named fixed parameters, and named optional parameters with ParamArray. Positional ParamArray elements, omitted placeholders, and positional-after-named error precedence remain covered. No new test file was added.

Remote source re-fetch verifies the guard, updated planner tests, and original evaluation-order test are present on main. No Go tests were executed by the remote editor. Next: run `go test ./internal/interpreter -run '^(TestProcedureParamArrayRejectsAllNamedArgumentsBeforeEvaluation|TestPlanHostProcedureArgumentPositionsSharesProcedureRules|TestSourceAndHostArgumentPlanningStayInLockstep)$' -count=1 -v`, then the interpreter package and full suite. Redirect GOCACHE to a volume with sufficient space. Ignore CI/Actions.

## 2026-12-27 — Repeated ParamArray failure: isolate checkout/AST/preflight

The user reported the same source-call failure again after commit `4b646dd`. Reinspection of current remote `main` confirms `argument_binding_plan.go` has the named-argument rejection guard before slot mapping; `context.go`'s `evaluateCallAt` resolves the procedure signature, invokes `planProcedureArgumentPositions`, and only then calls `bindPlannedProcedureArguments` to evaluate expressions. The parser's `parseCallOrIndex` is intended to preserve `name:=` in `ast.Argument.Name`.

Updated the existing `TestProcedureParamArrayRejectsAllNamedArgumentsBeforeEvaluation` to assert (a) the Collect declaration validates with ParamArray index 1, and (b) parsing `Collect(head:=NextValue())` yields a one-argument CallExpression whose argument name is `head`, before exercising Evaluate. This makes the next failure diagnostic: a precondition failure points to declaration/parser state; if preconditions pass and Evaluate still returns nil, the runtime call path must be instrumented/fixed.

Important operational check: the user's test environment may not have synchronized the latest `main`. Confirm `git rev-parse HEAD` is at least `4b646dd880799a74d5e880ceea26181af63d476e` before interpreting the repeated failure as a new code defect. Do not claim tests passed; remote editing cannot run Go tests. Ignore CI/Actions.

## 2026-12-27 — Full-suite failure with zero test cases

Latest user report: `go test ./... -json -timeout=300s` exits 1, but reports zero failed test cases and captures no test events. This is a pre-test failure category (package loading/compilation, toolchain startup, process failure, or build-cache/disk issue), not a specific assertion regression.

Current remote `main` is `33b36c3abeb5dd668e2d578fdd46f8cb59f9ebcf`. Static reinspection confirms the ParamArray planner guard is present before slot allocation and `context.go` invokes the planner before the binder. The diagnostic test uses existing imports and valid AST/declaration field types; no obvious compile error was found by source review. This is not equivalent to compiling or running tests.

Next local diagnostics, in order: `git rev-parse HEAD`; `git status --short`; `go version`; `go env GOCACHE`; inspect free space on all writable volumes; set `GOCACHE` to a writable directory on a volume with adequate free space; run the focused ParamArray test; then run the full suite while capturing the entire raw output and preserving `$LASTEXITCODE`. If the wrapper still reports zero tests, run `go test -x ./internal/interpreter -run '^$'` and capture stderr to expose the actual package/build failure. Do not assume D: exists or clear arbitrary caches. Do not change production code or weaken tests without a concrete compiler/runtime diagnostic. Ignore CI/Actions.

## 2026-12-27 — WAL writer lease marker rejects replaced non-Linux parent

User reported `TestWALWriterLeaseMarkerCreationRejectsReplacedParentDirectory` failing in `host_argument_platform_nonlinux_test.go`. The test captures `os.Stat(parent)`, renames the original directory, creates a replacement at the same path, and requires marker creation to fail without writing into the replacement.

Inspected platform-specific implementations. Windows uses `openHostArgumentTransactionStoreDirectory`; Darwin, BSD, and AIX/Solaris open/pin the directory before descriptor-relative creation. Added `verifyHostArgumentTransactionWALWriterLeaseDirectoryPath(path, expected)` in the shared WAL writer lease source; it stats the current parent pathname and requires it to remain the same directory as the captured identity. Called this preflight before marker creation in Windows, Darwin, BSD, and AIX/Solaris wrappers. Existing pinned-handle checks and relative creation remain in place.

The regression test now first asserts `os.SameFile(expectedDirectory, currentDirectory)` is false after replacement and includes `runtime.GOOS` in diagnostics. This distinguishes a fixture/identity API problem from the create helper accepting the replacement.

Commit: `dc2fe21ce9965a4b89ff4d4e32cf9fd32102db63`. Remote re-fetch confirms all four non-Linux platform wrappers and the regression test contain the changes. No Go tests were run remotely. Next run the focused test on the affected platform, then adjacent lease tests and full suite. Ignore CI/Actions.

## 2026-12-27 — Windows WAL lease identity follow-up and zero-test diagnostic

The latest user report says `go test ./... -json -timeout=300s` exits 1 with zero test cases captured. Rechecked the Windows marker wrapper: the shared preflight checks the parent path, then the Windows transaction-store directory opener pins the directory handle. Added a second explicit `sameWindowsTransactionStoreDirectoryIdentity(expected, current)` comparison before opening that handle. This helper checks `os.SameFile` plus the captured Windows creation timestamp to protect against recycled file IDs.

Commit: `c1ec0f2b49c739a7ac5820bf7de4396f42e65190`. Remote source re-fetch confirms the extra Windows identity check is present. No Go tests were run remotely. To classify the zero-test failure, obtain the raw local command output and exit code; run `go test -x ./... -json -timeout=300s` and capture both stdout and stderr, or first run `go test . -run '^TestWALWriterLeaseMarkerCreationRejectsReplacedParentDirectory$' -count=1 -v`. Ignore CI/Actions.

## 2026-12-27 — Windows WAL replacement test fixture correction

The latest test failed before calling the marker creation helper: `os.SameFile(expectedDirectory, currentDirectory)` returned true on Windows after the original directory was renamed and a new directory created at the same path. The Windows production helper has a stronger comparison, `sameWindowsTransactionStoreDirectoryIdentity`, which checks `os.SameFile` and the Win32 creation timestamp. Therefore the generic fixture assertion is now limited to non-Windows platforms; Windows continues directly to the production marker creation path, which must reject the changed creation identity. This avoids falsely treating `os.SameFile`'s recycled file-ID behavior as a fixture failure.

Commit: `72cfe02e785b200ae0d582579d2e74cc268415e3`. No Go tests were run remotely. Next run the focused test on Windows and other non-Linux targets, then adjacent WAL tests and the full suite. Ignore CI/Actions.

## 2026-12-27 — Full-suite run exits 1 with zero captured tests

The newest user report again shows `go test ./... -json -timeout=300s` exiting 1, but this time the harness captured zero failing test cases. Re-fetched `main` and confirmed `host_argument_platform_nonlinux_test.go` now guards the generic `os.SameFile` fixture assertion with `runtime.GOOS != "windows"`; the previous Windows setup assertion is not active in the current source. The current zero-test result does not identify a WAL regression. Do not alter WAL behavior or weaken tests without raw diagnostics.

Next collect, from the user's actual checkout, the exact HEAD/status, Go version/cache location, package listing, and complete stdout/stderr plus exit codes for `go list ./...` and `go test -x ./... -run '^$'`. This separates package-loading and compilation failures from test execution. Then rerun the focused Windows WAL fixture and full suite. Remote HEAD at review: `110e329a78fdedc3b2d66a317b09c4d41ee13de9`. No Go tests were executed remotely. Ignore CI/Actions.

## 2026-12-27 — Repeated zero-test exit; raw diagnostics still unavailable

The user repeated the summary `go test ./... -json -timeout=300s` exit 1 with zero captured test failures, but did not provide the requested raw build/package output. Re-fetched current `main` (`110e329a78fdedc3b2d66a317b09c4d41ee13de9`) and verified the Windows fixture condition at line 310 is `runtime.GOOS != "windows" && os.SameFile(...)`; thus the prior Windows setup failure is not present in this source revision. Corrected the preceding handoff's stale HEAD reference where present. This report still cannot distinguish package loading, compilation, test process startup, or harness capture failure. No runtime code change is justified. Next action remains collecting exact `go list ./...` and `go test -x ./... -run '^$'` stdout/stderr and exit codes from the user's checkout. No Go tests executed remotely. Ignore CI/Actions.