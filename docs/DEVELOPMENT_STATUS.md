

## 2026-12-22 — Latest 172-failure Owned Reference report reconciliation

- Remote `main` HEAD confirmed: `575797de42a07f0c52ccf750b34c2533948ba2ea`.
- Rechecked `TestAutomationOwnedReferenceConcurrentRetryCleanupProcessesReentrantPendingWithoutLoss`: the test declares VT_I4 through `AutomationOwnedByRefValue`; Stage validates the declared VARTYPE after cloning and returns the incompatibility error. A reentrant rejected candidate is queued while cleanup is active, avoiding concurrent Release callbacks. The reported nil error does not match this source path.
- Rechecked `TestAutomationOwnedReferenceStageBatchRetainsNestedCloneRollbackCleanup`: the fixture includes valid SAFEARRAY bounds; `CloneOwnedAutomationValue` marks failed rollback of earlier successful siblings for deferred first retry, and StageBatch returns without retrying that scope in the same admission pass. The reported repeat-release failure does not match this source path.
- Rechecked `TestAutomationOwnedReferenceTransactionCommitTransfersAndReleases`: Commit releases transaction, global commit, and cell locks before invoking owner cleanup. The provided timeout excerpt ends before the blocked test goroutine's frames; root cause remains unknown.
- No speculative source changes made. The current editing session cannot execute local Go commands. No test pass is claimed; CI ignored.
- Required next evidence: local `git rev-parse HEAD`, `git status --short`, focused first-two test output, and complete `GOTRACEBACK=all` output for the standalone Commit test with `-timeout 30s`.
