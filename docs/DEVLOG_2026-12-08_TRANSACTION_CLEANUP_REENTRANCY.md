# 2026-12-08 — Owned transaction cleanup re-entry

## Regression added

Added `internal/runtime/automation_owned_reference_transaction_cleanup_test.go` with `TestAutomationOwnedReferenceTransactionReentrantStageDuringCommitQueuesCleanup`.

The test drives a transaction through Commit while an old owner's external Release callback is blocked. During that callback:

1. A second goroutine calls `RetryCleanup`; it must return promptly instead of waiting behind the active callback.
2. `LifecycleStatus` must preserve the committed business outcome while reporting cleanup as incomplete.
3. The Release callback re-enters `Stage` after Commit has closed the transaction. The rejected staged owner must be queued rather than released concurrently or lost.
4. After Commit's active cleanup pass finishes, a later `RetryCleanup` must release the queued owner exactly once and transition lifecycle cleanup status to complete.

The regression intentionally distinguishes transaction outcome from cleanup completion: the commit remains committed even though a late rejected Stage still requires cleanup.

## Commits

- `3cfb1ef9` — initial test-file creation (superseded by the corrected contents).
- `54bd98ce` — transaction cleanup re-entry test.
- `e74690c1` — closure-scope correction.

## Verification

Not executed. No gofmt, focused tests, full suite, race detector, vet, or Windows/amd64 build is claimed. The shared helper `closeDuringRetryReference` is defined in the existing cell cleanup regression test file in the same package.

## Next

- Add a retry-failure variant for the reentrantly queued owner and verify stable acquisition ordering with both owner and clone-scope cleanup.
- Audit concurrent Commit/Rollback terminal-state arbitration and transaction cleanup queues for duplicate ownership.
- Obtain actionable Linux and Windows CI logs before treating any test as verified.


## Retry failure and terminal-state arbitration follow-up

Extended `internal/runtime/automation_owned_reference_transaction_cleanup_test.go`:

- Added `TestAutomationOwnedReferenceTransactionReentrantStageReleaseFailureIsRetryable`. A Release callback re-enters Stage after Commit; the rejected candidate is queued, its first Release fails, and a second RetryCleanup succeeds. The test expects exactly two Release attempts for that candidate.
- Extended `TestAutomationOwnedReferenceTransactionReentrantStageDuringCommitQueuesCleanup` to race Rollback against the blocked Commit Release callback. Because Commit has already published and set the terminal state before invoking external cleanup, Rollback must promptly reject rather than reverse the committed outcome.

Commits:
- `868d5ce0` — failed-then-successful Release retry regression.
- `4493c53f` — concurrent Rollback rejection assertion.

Verification remains pending; no gofmt, focused tests, race, vet, or Windows execution is claimed.


## CI observation

Push workflow for `4493c53f` (run `47906894836`) completed with failure. Both Go 1.23 jobs have no step summaries and no job log URLs. This does not reveal whether a runner executed source commands. The regression tests remain unverified; do not infer either source failure or success.


## StageBatch atomicity and cleanup ordering regressions

Added two more focused tests in `internal/runtime/automation_owned_reference_transaction_cleanup_test.go`:

- `TestAutomationOwnedReferenceTransactionStageBatchReleasesReplacedOwnersInReverseCellOrder`: replaces two staged owners in one batch and asserts old owners are released in reverse stable cell order (B, then A).
- `TestAutomationOwnedReferenceTransactionStageBatchValidationFailureIsAtomic`: supplies a type-incompatible replacement and verifies the existing staged set remains unchanged while already-cloned candidates are cleaned up.

Commits:
- `8b8f5772` — deterministic reverse cleanup order.
- `648e6802` — failed batch validation remains atomic.

These are regression additions only; no runtime behavior change was made. Tests and formatting remain unexecuted.


## CI observation — StageBatch regressions

- Push workflow `47907397712` for commit `648e6802` completed with failure. Both Go 1.23 jobs expose no steps and no job log URLs. It is not possible to determine from this result whether source commands ran. StageBatch regressions remain unverified.


## StageBatch callback re-entry and failed Release recovery

Added:
- `TestAutomationOwnedReferenceTransactionStageBatchCleanupCallbackCanReenterStageBatch`: an old staged owner's Release callback re-enters StageBatch while the outer batch cleanup owns the cleanup lock. The nested batch replaces the current staged set; displaced owners must be queued and drained on a later RetryCleanup in deterministic reverse order.
- `TestAutomationOwnedReferenceTransactionStageBatchReleaseFailureIsRetryable`: when releasing a replaced staged owner fails, StageBatch reports a cleanup error, retains the owner, and RetryCleanup completes the release on the next attempt.

Commits:
- `78848772` — initial StageBatch re-entry and retry coverage.
- `dd87f145` — corrected re-entry trigger to occur from the active old-owner Release callback, so the test exercises the intended lock/re-entry path.

No source implementation changes were needed based on inspection; execution is still pending.


## CI observation — StageBatch re-entry and retry

- Push workflow `47907916067` for `dd87f145` completed with failure. Both Go 1.23 jobs expose no steps and no job log URLs. The result does not establish whether Go commands ran; new tests remain unverified.


## Mixed clone rollback scope and staged-owner cleanup

Added `TestAutomationOwnedReferenceTransactionStageBatchRetainsMixedCloneRollbackAndOwnerCleanup` in `internal/runtime/automation_owned_reference_transaction_cleanup_test.go`.

The regression combines two independent cleanup obligations in one failed StageBatch:
- A successfully cloned candidate owner whose cleanup fails once when StageBatch unwinds the partially prepared batch.
- A nested `AutomationCloneError.Cleanup` scope whose first rollback Release fails while the nested clone provider reports failure.

The test checks that both obligations remain reachable by the transaction, that RetryCleanup retries each failed cleanup exactly once, and that the still-active transaction remains open until explicit Rollback.

Commits:
- `8b1dab39` — initial mixed cleanup regression.
- `647ad6b1` — scalar baseline values for both transaction cells.
- `f22f326c` — use a nested AutomationCloneError cleanup scope to model the real clone rollback contract.

No runtime implementation change was made. Test execution remains pending.


## CI observation — mixed cleanup regression

- Push workflow `47908715619` for `f22f326c` completed with failure. Both Go 1.23 jobs have no step records or job log URLs. The workflow result does not show whether source commands ran; the mixed-cleanup test remains unverified.


## StageBatch mixed-cleanup ordering assertion

Strengthened `TestAutomationOwnedReferenceTransactionStageBatchRetainsMixedCloneRollbackAndOwnerCleanup` to assert the exact cross-class cleanup sequence, not only retry counts:

1. The nested clone rollback scope performs its initial failed Release during clone unwinding.
2. The already-cloned candidate owner is then released and fails while StageBatch unwinds.
3. RetryCleanup retries the newer clone-scope obligation first.
4. RetryCleanup then retries the earlier candidate-owner obligation.

Expected callback order: `clone-scope, candidate-owner, clone-scope, candidate-owner`. This directly checks that CloneError scopes and OwnedValue owners share one acquisition sequence and reverse-order retry policy.

Commit:
- `2b1a06d5` — assert cross-kind cleanup acquisition order.

Validation:
- Local Go 1.23.2 is available, but the repository is not present in the local container and outbound GitHub access is unavailable.
- CI run `47908715619` has no job steps, downloadable logs, or diagnostic artifacts; it therefore provides no source-level result.


## Panicking nested clone rollback callback

Added `TestAutomationOwnedReferenceTransactionStageBatchCloneRollbackPanicIsRetryable`.

The nested clone rollback scope now has a cleanup callback that panics on its first attempt and succeeds on retry. The test verifies:
- the panic is converted to `ErrAutomationResourceCleanupPanicked` rather than escaping the StageBatch call;
- the successfully cloned candidate owner is still cleaned during unwind;
- RetryCleanup retries only the failed clone scope;
- the exact callback sequence is `clone-scope, candidate-owner, clone-scope`.

Commit:
- `4b2f6f77` — cover panicking StageBatch clone rollback retry.

The test has not yet been executed locally or by an actionable CI job.


## CI observation — clone rollback panic regression

- Push workflow `47909870878` for `4b2f6f77` completed with failure. Both Go 1.23 jobs have no step records and no job log URLs. No source-level failure can be inferred; the new panic-retry test remains unverified.


## Clone rollback panic payload and lifecycle assertions

Strengthened `TestAutomationOwnedReferenceTransactionStageBatchCloneRollbackPanicIsRetryable`:

- Named the injected cleanup panic cause and asserted it remains discoverable through `errors.Is`.
- Asserted the typed `AutomationResourceCleanupPanicError` is present and retains the exact panic payload in `Value`.
- Asserted the transaction is Active with cleanup incomplete after the initial panic, then Active with cleanup complete after RetryCleanup. The transaction remains open until explicit Rollback.
- Retained the exact cleanup callback sequence `clone-scope, candidate-owner, clone-scope`.

Test commit: `8671306790423db917470ddd38d7bcb314af646d`.

Verification has not been run. The next validation step is to execute the focused StageBatch test and the full Go/race/vet/Windows matrix on runners that actually allocate and publish step logs.


## Independent StageBatch cleanup panic regression

Added `TestAutomationOwnedReferenceTransactionStageBatchRetainsMultipleCleanupPanics`.

The test deliberately causes two different cleanup obligations to panic during the same failed StageBatch operation: nested clone-scope rollback and candidate-owner release. It verifies both original panic payloads remain discoverable through `errors.Is`, both cleanup callbacks are attempted despite the first panic, and RetryCleanup retries each pending obligation in the established order. The test also verifies cleanup completion does not make the still-open transaction terminal.

Commits: `81a19bb00390658ce36e1959db90aac799ac21c7`, `6f6a01fb673a9ba7fa884997d124b5a1395cf358`.

Execution remains unverified until a Go runner provides actual test logs.

## Independent resource-scope cleanup panic aggregation

Added `TestAutomationResourceScopeAggregatesIndependentCleanupPanicsAndRetriesAll` to cover the lower-level resource scope independently of the owned-reference transaction wrapper.

Two separately registered cleanup callbacks panic during the same close pass. The regression verifies the aggregate error preserves both panic causes, cleanup continues in reverse-registration order, both resources remain pending, and a later Close retries both exactly once. Scope status must transition from close-requested/incomplete with two pending resources to cleanup-complete with no owned resources.

Test commit: `093d01b54f71e74ed6a0d75bdf051b50f0437907`.

Test execution remains unverified pending a runner that actually starts and publishes Go test logs.

## Multi-level resource dependency retry coverage

Added `TestAutomationResourceScopeMultiLevelDependenciesBlockDescendantsAndRetry`.

The test exercises a three-level prerequisite chain alongside an independent resource. When root cleanup fails, middle and leaf callbacks must not run, but independent cleanup must still complete. A subsequent Close retries root and then releases middle and leaf in dependency order. This extends the prior single-edge prerequisite test to a realistic nested native-resource ownership graph.

Test commit: `f6caa7a52e595823f83fd2c4abc6962c4f08af83`.

Validation remains pending until CI allocates a runner and exposes test logs.

## Property setter dispatch-slot validation

The dispatch parameter builder previously handled the synthetic property value before validating its shape. Consequently, contradictory metadata (for example, a property value also marked ByRef or ParamArray) could pass through unchecked, while an LCID/retval collision could be silently skipped by the earlier metadata branch.

The builder now rejects these contradictory shapes and retains the COM-specific rule that the assigned value is emitted through the reserved `DISPID_PROPERTYPUT` slot. A table-driven regression covers named, ByRef, reference-bearing, ParamArray, variadic, LCID, and retval collisions.

Implementation commit: `28eb9eaf8eb2caa116fdede2d84212702fd50cf0`; test commit: `3978bec6fcc85a59ff48a2e2ea39ef9c93b05267`. CI validation remains pending.

## Optional Missing argument contract

Dispatch argument marshaling now treats Missing as a dedicated argument-list sentinel rather than an ordinary Variant payload. The explicit `Missing` flag must agree with `Value.Kind() == MissingKind`; a Missing argument must correspond to an optional formal parameter. Property setter assigned values cannot be Missing.

This preserves valid optional positional holes and named optional omissions while rejecting contradictory metadata that could otherwise cause an adapter to misinterpret an argument as omitted.

Implementation commits: `63caa60a169a0be812dbb88aedb88b24e36ac5b4`, `bb54b893557a36296c62f743a954b1fc61023a44`; regression tests: `789baf9195a6c1ddf7e242547f3fd1172501f313`. CI validation remains pending.

## Reserved dispatch metadata slot validation

The DISPPARAMS builder previously skipped LCID and retval slots immediately. It now validates their structural role first: one slot cannot be both roles, duplicate LCID/retval slots are rejected, and metadata-only slots cannot carry named, ByRef, reference, ParamArray, or variadic argument behavior. A single valid LCID and retval remain omitted from the caller argument array.

Implementation commit: `9f6be0975c6f5a9ed6e106a3417beb6078a85768`; regression tests: `d300dd631744059df0c5a57df1bab96e197c906f`. CI validation remains pending.

## ByRef base VARTYPE preflight

Centralized Automation ByRef base-type shape validation and moved it to the beginning of each ByRef binding iteration. Invalid VT_BYREF-containing or unsupported typed-array base types now fail before invoking caller-provided lifecycle/identity callbacks or reading storage. ByVal entries do not consume a ByRef descriptor and their baseTypes values remain unused. Also removed an unreachable duplicate error branch after snapshot acquisition.

Implementation: `18ee6da5`, `173396bf`, `51a95f8c`; tests: `9fa83a85`. CI validation remains pending.

## Native ByRef descriptor preflight

The Windows native ByRef builder now validates the complete descriptor shape and supported base VARTYPE before reading the caller's reference. This prevents malformed descriptors from triggering host callbacks or snapshots before rejection. Initialized and uninitialized native allocation paths share the same validator. Added a Windows regression test asserting invalid descriptors do not read caller storage.

Implementation: `caee4be5`; test: `2b24781f`. Windows-native execution remains pending runner allocation.

## DECIMAL ByRef output initialization

Fixed a width mismatch in pure [out] initialization: native VT_DECIMAL ByRef storage is a 16-byte DECIMAL structure, not an eight-byte scalar cell. InitializeOutput now clears all 16 bytes. Added a Windows regression test that seeds the entire structure and verifies full zeroing.

Implementation: `94bc8cf1`; test: `463c5bf5`. Windows-native execution remains pending runner allocation.