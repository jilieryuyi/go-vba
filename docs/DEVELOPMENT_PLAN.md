

## 2026-12-22 — Reconcile latest three Owned Reference failures

- [x] Confirmed remote `main` HEAD is `575797de42a07f0c52ccf750b34c2533948ba2ea`. The current branch includes the explicit VT_I4 ByRef declaration in `TestAutomationOwnedReferenceConcurrentRetryCleanupProcessesReentrantPendingWithoutLoss`, the valid SAFEARRAY bounds in `TestAutomationOwnedReferenceStageBatchRetainsNestedCloneRollbackCleanup`, and the StageBatch deferred-first-retry logic in `internal/runtime/automation_value.go` / `internal/runtime/automation_owned_reference.go`.
- [x] Re-traced the reentrant Stage path: a declared-type mismatch is returned by Stage; while `cleanupMu` is held by the active Release pass, the rejected candidate is queued for same-pass cleanup instead of invoking Release concurrently. The report's nil Stage error is inconsistent with this current source path and must be reconciled against the tested checkout SHA before modifying the type contract.
- [x] Re-traced nested sibling rollback: the first successful clone is released during `CloneOwnedAutomationValue` rollback; `deferFirstRetry` is carried into StageBatch and prevents an immediate second attempt. The reported duplicate-attempt assertion is inconsistent with the current committed path; exact-checkout reproduction is required.
- [x] Re-read the Commit test's sequential Begin/Stage/Commit/Read/Close body and Commit's lock-release boundary. All transaction/global/cell locks are released before external Release callbacks. The supplied stack is truncated before the blocked test goroutine, so no lock-order change is justified.
- [ ] Reconcile local `git rev-parse HEAD` and `git status --short` with the remote SHA above; run the three focused tests against that exact clean checkout.
- [ ] Capture complete standalone timeout evidence with `GOTRACEBACK=all go test ./internal/runtime -run '^TestAutomationOwnedReferenceTransactionCommitTransfersAndReleases$' -count=1 -v -timeout 30s`; include every goroutine, especially the blocked test goroutine.
- [ ] If the three failures reproduce on the exact HEAD, capture the complete test output and inspect the actual failing call frames before changing cleanup or synchronization semantics.
- No source change is made in this reconciliation: the current source already contains the previously identified fixes, and the report does not identify a new reproducible root cause. Go tests are unavailable in this GitHub editing session; no passing result is claimed. CI ignored.

| Work item | Status | Progress |
|---|---|---:|
| Reconcile reentrant Stage nil-error report | Current source path verified; failing checkout SHA required | 85% |
| Reconcile nested clone duplicate rollback report | Current deferred retry path verified; execution pending | 85% |
| Commit transfer/release timeout | Blocked on complete goroutine dump | 20% |
| Focused and full local Go tests | Not run in this environment | 0% |
