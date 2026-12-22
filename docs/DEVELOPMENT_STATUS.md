

## 2026-12-22 — Latest 172-failure Owned Reference report reconciliation

- Remote `main` HEAD confirmed: `575797de42a07f0c52ccf750b34c2533948ba2ea`.
- Rechecked `TestAutomationOwnedReferenceConcurrentRetryCleanupProcessesReentrantPendingWithoutLoss`: the test declares VT_I4 through `AutomationOwnedByRefValue`; Stage validates the declared VARTYPE after cloning and returns the incompatibility error. A reentrant rejected candidate is queued while cleanup is active, avoiding concurrent Release callbacks. The reported nil error does not match this source path.
- Rechecked `TestAutomationOwnedReferenceStageBatchRetainsNestedCloneRollbackCleanup`: the fixture includes valid SAFEARRAY bounds; `CloneOwnedAutomationValue` marks failed rollback of earlier successful siblings for deferred first retry, and StageBatch returns without retrying that scope in the same admission pass. The reported repeat-release failure does not match this source path.
- Rechecked `TestAutomationOwnedReferenceTransactionCommitTransfersAndReleases`: Commit releases transaction, global commit, and cell locks before invoking owner cleanup. The provided timeout excerpt ends before the blocked test goroutine's frames; root cause remains unknown.
- No speculative source changes made. The current editing session cannot execute local Go commands. No test pass is claimed; CI ignored.
- Required next evidence: local `git rev-parse HEAD`, `git status --short`, focused first-two test output, and complete `GOTRACEBACK=all` output for the standalone Commit test with `-timeout 30s`.

 

## 2026-12-22 — Repeated 155-failure report

- Latest report: 155 aggregate failures (down from 172), but the same three tests and assertion lines recur: reentrant Stage returns nil, nested clone earlier sibling release count is wrong, and Commit times out after 10 seconds.
- Remote `main` at review time: `2c10feb6d8463954f06f8548dc5128de11dff9b1`.
- Current test/source inspection confirms the VT_I4 declaration is made before transaction Begin; Stage checks the declared type after cloning and returns through `closeRejectedStage`. The nested clone code attempts rollback of earlier acquired siblings and defers a second cleanup attempt after failed rollback. Commit's visible test is sequential, and its cleanup callbacks execute after transaction/cell/global locks are released.
- These source paths do not explain the reported assertions. No code was changed without a reproduction because changing cleanup or lock semantics speculatively risks resource loss or deadlock.
- The provided timeout remains truncated before the blocked test goroutine. A complete `GOTRACEBACK=all` dump is required.
- Shell-level GitHub access fails DNS resolution in this session; no local Go tests were run. No passing result claimed. CI ignored.



## 2026-12-22 — Reentrant cleanup ordering fix

- New failure detail: first cleanup pass emitted [B A N] rather than required [B N A]. This showed rejected Stage work was retained but drained only after the entire detached batch, violating global LIFO acquisition order.
- Committed a change in internal/runtime/automation_owned_reference.go: RetryCleanupStatus now drains the immediate rejected-Stage queue after each detached callback, before processing older detached owners. Cleanup callbacks remain outside tx.mu; failures remain queued for retry.
- Nested Clone assertion and Commit timeout remain unresolved. The visible Clone path attempts rollback of the earlier acquired sibling before returning its retained cleanup scope; the local test result still needs exact checkout verification. Commit excerpt still omits the blocked goroutine.
- No Go tests run in this GitHub-only session. No passing result claimed. CI ignored.
