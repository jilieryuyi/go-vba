# 2026-12-21 — SAFEARRAY bound validation and Windows Automation audit continuation

Target branch: `main`
Checkpoint HEAD: `ad412a519d99a92e7979ae9765670b543558044a`

## Incremental plan

- [x] Inspect the current SAFEARRAY bound conversion path and confirm the Windows LONG endpoint range is checked before count conversion.
- [x] Reject `Upper < Lower` before unsigned subtraction. This prevents reversed extreme LONG endpoints from wrapping to a small positive `cElements`.
- [x] Add a regression for the reversed extreme pair `LONG_MAX..LONG_MIN` in the existing SAFEARRAY Windows test module; do not create another test file.
- [x] Record the code, regression, and plan/status commits in the main-branch history.
- [ ] Validate the current HEAD on Windows native Automation and Linux Go tests; the current push workflow is queued, not passed.
- [ ] Continue A2: review SAFEARRAY bounds, dimensions, element-count overflow, index mapping, nested-array ownership, and cleanup retry semantics. Add only demonstrated regressions to existing SAFEARRAY test files.
- [ ] Continue A3/A4 only after each SAFEARRAY ownership boundary is reconciled; retain native ABI semantics and do not suppress unsafe.Pointer diagnostics.
- [ ] Run Windows Vet/checkptr/native tests, Linux tests/race/vet, and Windows amd64/arm64 cross-compilation; record each result independently.

## Progress and acceptance

- SAFEARRAY reversed-bound implementation: complete.
- Regression coverage: complete in the existing SAFEARRAY test module.
- Documentation checkpoint: complete.
- A2 audit package: still in progress; the single bounds fix does not complete the package.
- Overall Windows Automation audit package: A1 inventory complete; A2–A5 remain open. Keep the previously recorded 1/5 (20%) package progress until a full package acceptance gate is met.
- CI: push run #26677 (run ID `50707350419`) for this HEAD is queued. Jobs `Test (Go 1.23)` and `Windows native Automation (Go 1.23)` have no execution steps yet. No test pass is claimed.

## Relevant commits

- `dc1e774f88f2716fe13fbcd1cc02f4382ae148b9` — reject reversed SAFEARRAY bounds before unsigned count.
- `f30ed7f35e5a1249d85d870a871c5b1e69a5bec4` — regression for reversed extreme SAFEARRAY endpoints.
- `c8a8376612dd2dd82bba3c189aac06b4a408087a` — track the fix in the plan.
- `ad412a519d99a92e7979ae9765670b543558044a` — record the audit checkpoint.

## Test-file policy

Keep SAFEARRAY bounds, dimension, index, element, and lifecycle tests in the existing SAFEARRAY Windows test files. Do not add a one-off test file for an individual boundary.

## Follow-up — SAFEARRAY destroy callback ABI consistency

- [x] Reconcile SAFEARRAY test fakes with the production `safeArrayDestroyCall(uintptr) uintptr` contract. The SAFEARRAY descriptor is an opaque native COM handle, not Go-owned memory.
- [x] Correct all 11 stale test callback signatures in the existing `internal/runtime/automation_safearray_windows_test.go`; preserve uintptr identity comparisons and call forwarding.
- [ ] Validate Windows native test compilation and execution in Actions; do not mark this compile repair validated until the job runs.
- Commit: `1328610621fe4b73c654cd3f3ba34ad634f9401a`.

## Follow-up — align native SAFEARRAY rank with portable runtime limit

- [x] Introduce one shared `maxArrayDimensions` constant (60) alongside the portable array element limit.
- [x] Apply the same rank limit in `arrayElementCount` and at the Windows `SafeArrayGetDim` boundary, before allocating the bounds slice or calling per-dimension APIs.
- [x] Add a regression in the existing `automation_safearray_windows_test.go` module: a 61-dimension descriptor is rejected and neither LBound nor UBound is called.
- [ ] Validate Linux tests and Windows native Automation tests in CI; run #26686 is queued.
- Commits: `c9b450e2cd173a7fa1d172fff8909423ae2681e4`, `cef640b2ee0fe70a54dcaaa84f21c59e7a86551c`, `86f849829df055b8748c592e564bfe60e902a518`, `86f331ef9e0e66f7d7cb7f1454494c0c26e8588a`.

## Follow-up — enforce limits at native SAFEARRAY construction boundary

- [x] `nativeSafeArrayBounds` independently enforces the shared 60-dimension runtime limit instead of relying only on callers to validate first.
- [x] Validate total element count against `maxArrayElements` before allocating native bound storage, preventing direct helper callers from constructing descriptors outside runtime capacity.
- [x] Preserve distinct zero-rank diagnostics from the oversized-rank diagnostic; retain the existing zero-dimension regression expectation.
- [x] Extend the existing SAFEARRAY Windows test module for excessive rank and total element count.
- [ ] CI validation pending: latest push run #26691 / ID `50707832158` is queued; Linux and Windows native results are not available yet.
- Commits: `230b4a4cecb7fed4d636edda88a7b0083bfff28d`, `0f30b99b7c2b022fa4df54c4086757487e9ff4d9`, `c0df1c4af7e18eca2cbf68edc862e85d6de63bc2`.

## Next audit slice

- [ ] Review SAFEARRAY coordinate conversion against COM's right-to-left dimension numbering, including asymmetric non-zero lower bounds.
- [ ] Review native SAFEARRAY element count and index API behavior at zero/maximum limits.
- [ ] Continue nested SAFEARRAY ownership and cleanup retry tests in the existing grouped test modules.

## Follow-up — COM multidimensional element index order

- [x] Corrected `safeArrayIndices`: portable bounds remain left-to-right, but native `SafeArrayGetElement` / `SafeArrayPutElement` index vectors are emitted right-most dimension first (`rgIndices[0]`).
- [x] Updated the existing 2-D non-zero-bound regression and added an asymmetric 3-D regression with unequal extents and distinct lower bounds.
- [ ] CI validation pending: Windows native Automation and Linux Go jobs for the latest code commit have not yet completed.
- Evidence: Microsoft Learn documents the right-most/least-significant dimension at `rgIndices[0]` for both GetElement and PutElement.
- Commits: `1b6a4593ffbdfebfc3eaa1c33f70eedee98c40d5`, `4e4e9423a3b7144790069602f1838abc5c6b3add`.

## Remaining A2 work

- [ ] Add/verify an integration-level native round-trip test that asserts actual SAFEARRAY Get/Put values, not only the index-vector helper.
- [ ] Continue nested SAFEARRAY ownership, cleanup retry, and re-entrant Close audit.

## Follow-up — verify native SAFEARRAY writes

- [x] Added a native-builder regression that captures every `SafeArrayPutElement` index vector for an asymmetric 3-D array.
- [x] Asserted native `SAFEARRAYBOUND` descriptor ordering and first/last COM index vectors, complementing the earlier `Element`/GetElement regression.
- [ ] CI pending for latest test commit `9ed4f502782ad164876e4fce4a58051aa38b1c73`; no local or CI pass is claimed.
- [ ] Next: add a callback-backed Get/Put round-trip value test and continue nested ownership cleanup review.

## Follow-up — multidimensional native round-trip

- [x] Added a callback-backed 3-D Put/Get round-trip regression using asymmetric dimensions and non-zero lower bounds.
- [x] The test stores values by the actual COM index vector passed to PutElement, then retrieves by the actual vector passed to GetElement and checks all 12 values.
- [ ] CI pending; the test has been committed but is not yet confirmed by a CI result.
- [ ] Continue audit of nested SAFEARRAY ownership transfer, failed VariantClear retention, and cleanup ordering.

## Verification refinement

- [x] The 3-D round-trip regression now independently asserts all 12 expected COM coordinate vectors and their stored values, rather than relying only on matching Put/Get behavior.
- [ ] CI pending for latest test commit `6030942a7ed57b0aa7f5ea4cb819dbd7ced50484`.

## Nested construction failure-path coverage

- [x] Added a regression where the nested SAFEARRAY's own SafeArrayPutElement fails before it can be transferred into the parent.
- [x] Verified the outer array never receives an incomplete nested descriptor.
- [x] Verified the scalar temporary VARIANT is cleared once and the nested then outer descriptors are destroyed in dependency-safe order.
- [ ] CI pending for this regression; local execution is not available in this workflow.

## Ownership race audit — scope close vs SAFEARRAY transfer

- [x] Found that `AutomationResource.Disown` did not reject an owner scope that had already started closing (or still had active-use leases), unlike `TransferTo`.
- [x] Made disown atomic with the owning-scope state check: reject after close is requested, during cleanup, or while a scope lease is active.
- [x] Added a Windows SAFEARRAY regression that blocks an in-flight scope close, attempts `TransferToVariant`, and verifies transfer is rejected and the scope remains the sole cleanup owner.
- [ ] CI pending for the code and regression commits; local test execution is not available here.

## Active-use lease ownership regression

- [x] Added a focused resource-scope test proving Disown is rejected while an active-use lease exists.
- [x] Verified rejected Disown leaves the resource registered and does not run cleanup.
- [x] Verified Disown succeeds after lease release, detaches the resource, and prevents later scope cleanup.
- [x] Reviewed recursive SAFEARRAY construction: each nested descriptor is temporarily owned by the VARIANT until VariantClear; failed VariantClear remains scope-owned and dependency ordering delays outer destruction.
- [ ] CI pending for the lease regression commit; no local execution is available here.

## Three-level nested SAFEARRAY ownership

- [x] Added a three-level root/child/grandchild construction regression in the existing Windows SAFEARRAY test module.
- [x] Asserted each nested descriptor is inserted into its immediate parent with the expected VARTYPE and pointer.
- [x] Asserted temporary VARIANT cleanup destroys grandchild before child, then scope cleanup destroys root.
- [x] Asserted repeated scope Close does not repeat successful destruction.
- [ ] CI pending for the three-level regression commit; no local execution is available here.

## Follow-up — ReDim Preserve rollback cleanup retry

- [x] Add a regression in the existing `internal/runtime/variant_test.go` for a ReDim Preserve operation that acquires one destination object lease, then fails while retaining a later source element.
- [x] Inject a transient Release failure while rolling back the partially built destination and assert that the failed cleanup remains in the source array's durable cleanup queue.
- [x] Retry the retained cleanup and verify the pending entry is removed and the destination lease is released exactly once after the successful retry; no new test file added.
- [ ] Validate focused runtime tests, full Linux tests/race/vet, and Windows native Automation tests in GitHub Actions. Latest main push run #26870 (ID `50716806484`) is pending; the previous run #26869 was cancelled. No test pass is claimed.
- Progress: regression authored; runtime validation pending.
- Evidence: implementation fix `c4af772ff90f5a091164b721fb8dce188a8494cf`; regression and plan update are tracked in the current continuation.
- Next: extend ReDim Preserve rollback coverage to multiple destination leases with mixed successful and failed Release callbacks, then audit cleanup-queue drain ordering/reentrancy and continue SAFEARRAY multidimensional index/ownership coverage.

## Follow-up — mixed ReDim rollback lease outcomes

- [x] Extend the existing runtime regression module with a multi-element ReDim Preserve failure: one destination lease releases successfully while another fails transiently.
- [x] Verify the successful sibling is not released again, only the failed lease remains queued, and a subsequent drain completes that lease.
- [x] Keep both ReDim rollback cases in `internal/runtime/variant_test.go`; no additional test file.
- [ ] CI validation remains pending for main HEAD `43b57bb15c451dbe5b09368d460575e670031e55`; new commits may cancel older push runs by workflow concurrency. Check the latest run rather than treating cancellation as a test failure.
- Progress: mixed-outcome regression authored; validation pending.

## Follow-up — nested UDT rollback with multiple failed Releases

- [x] Extended the existing `internal/interpreter/host_nested_array_udt_rollback_test.go` fixture to inject independent one-shot Release failures for multiple object identities.
- [x] Added a nested Array/UDT partial-clone regression where both A and B cleanup callbacks fail during rollback.
- [x] Asserted both failed cleanup handles remain pending, context Close retries both, and a repeated Close does not release either object again.
- [x] Kept coverage in the existing nested Array/UDT rollback test module; no new test file.
- [ ] CI validation not completed: push run `50717080672` for commit `d70eab135637187911ff09e1007251128a6d2f7a` was cancelled by Actions concurrency. This is not a test failure or a passing result; no local execution is available in this workflow.
- Progress: regression committed; runtime validation outstanding because the associated Actions run was cancelled.
- Next: audit Host array transaction compensation retry behavior, then continue SAFEARRAY nested VariantClear and ownership transfer failure-path coverage.

## Follow-up — multi-target Host array compensation failures

- [x] Expanded the existing Host array transaction fixture to cover three target properties without adding a test file.
- [x] Added ReDim and Erase cases where the final commit fails and both earlier reverse-order compensation writes fail independently.
- [x] Asserted the transaction error preserves the original commit error and both compensation errors.
- [x] Asserted rollback still attempts every compensation in reverse commit order (`b` then `a`) after the first compensation failure.
- [ ] CI validation pending for commit `5581dcf736a8a8e1631acc08c4059b02e4a8ad65`; no local test execution is available in this workflow.
- Progress: regression committed; validation pending.
- Next: investigate whether failed external Host compensation can be represented as durable retry work without violating Host write outcome semantics; then continue nested SAFEARRAY VariantClear failure tests.

## Follow-up — nested SAFEARRAY VariantClear retry

- [x] Added coverage in the existing `automation_safearray_nested_lifetime_windows_test.go` module for a nested SAFEARRAY descriptor whose first SafeArrayDestroy fails while clearing its temporary VARIANT.
- [x] Verified the first scope Close reports the HRESULT failure and retains the still-owned temporary VARIANT cleanup.
- [x] Verified a later scope Close retries VariantClear/SafeArrayDestroy successfully, does not double-destroy on repeated Close, and leaves the already-decoded Go value intact.
- [x] Kept this regression alongside existing nested SAFEARRAY lifetime tests; no new test file.
- [ ] Windows CI validation pending for commit `9d25d7c3a8320f46de6cedc5b7f6bdb868e91177`; Linux CI does not compile this Windows-only test file.
- Progress: failure/retry regression committed; native Windows execution pending.
- Next: audit ownership transfer and child-scope retention when nested VariantClear fails after successful SafeArrayPutElement; then inspect current CI concurrency behavior and resume Host compensation semantics.

## Follow-up — nested VariantClear failure after successful insertion

- [x] Added a regression to the existing `automation_safearray_late_cleanup_windows_test.go` for a nested SAFEARRAY temporary VARIANT after `SafeArrayPutElement` succeeds.
- [x] Injected a first-call VariantClear HRESULT failure and asserted the parent scope retains the temporary cleanup instead of losing the nested descriptor.
- [x] Verified a subsequent parent-scope Close retries VariantClear, then cleans the outer descriptor, and repeated Close does not repeat successful cleanup.
- [ ] Windows CI validation pending for regression commit `d725a7a9bb0de66ddb7a925a22595a8761377f47`; no local Windows execution is available in this workflow.
- Progress: post-insertion cleanup retry regression committed; validation pending.
- Audit note: the implementation's temporary resource is registered in the parent scope before SafeArrayPutElement. A failed temporary.Close therefore remains owned by that scope and is retried in reverse registration order before the outer descriptor cleanup.
- Next: verify the fake native insertion semantics and run Windows CI without allowing repeated push cancellations to be mistaken for validation; then return to Host compensation recovery semantics.

## Follow-up — audit Host compensation retry boundary and nested cleanup order

- [x] Audited multi-target ReDim/Erase commit and reverse compensation paths in `internal/interpreter/arrays.go`.
- [x] Confirmed current code attempts every compensation and joins all errors, but a failed external Host setter compensation is not durably queued for a later retry. The previous-value snapshots are transaction-scoped and released on return.
- [x] Deferred automatic Host compensation retry: the current Host setter outcome contract only reports whether a write committed and an error; it does not provide an idempotency token, compare-and-swap guard, or safe retry contract. Blindly replaying a setter later could overwrite a subsequent user/Host change. A durable retry design needs an explicit Host transaction/reconciliation contract, not just a closure queue.
- [x] Corrected the post-insertion VariantClear regression's native pointer nil check and strengthened it to assert nested descriptor destruction precedes outer descriptor destruction after retry.
- [ ] Windows CI validation pending; no local Windows execution available in this workflow.
- Progress: Host retry safety boundary documented; nested cleanup ordering regression committed.
- Next: inspect Host setter outcome interfaces and document a backward-compatible opt-in compensation capability, then continue SAFEARRAY multi-level failure ordering coverage.

## Follow-up — Host compensation outcome-aware regression

- [x] Audited the optional Host write outcome interfaces in `internal/runtime/members.go` and the corresponding lvalue adapters. They distinguish whether a Host write was published, including the important committed-with-error case.
- [x] Added ReDim and Erase regressions where the failing target publishes before reporting an error, then its compensation also publishes the previous value while reporting an error.
- [x] Asserted the transaction reports both the original commit failure and compensation error, still attempts the earlier target's compensation, and both Host properties end in their original array state.
- [x] Kept the coverage in the existing `host_array_transaction_outcome_test.go`; no new test file.
- [x] Sorted imports in the existing Windows SAFEARRAY test file.
- [ ] CI validation pending; check current Actions run and do not infer success from pending/cancelled runs.
- Progress: outcome-aware compensation regression committed; runtime validation outstanding.
- Next: continue auditing cleanup ownership when compensation reports committed-with-error for nested object-bearing arrays, then add a focused regression only if the current Host adapter ownership contract leaves a gap.

## Follow-up — object-bearing Host array compensation ownership

- [x] Added an object-reference-aware Host array fixture in the existing `host_array_transaction_outcome_test.go`; Host getters and setters use `CloneOwnedObjectReferences` and release replaced values according to the adapter ownership contract.
- [x] Added ReDim and Erase regressions where both the original Host write and the compensation publish object-bearing arrays before reporting errors.
- [x] Asserted context teardown plus Host-value teardown releases every cloned object-reference lease exactly once (active lease count returns to zero and clone/release counts match).
- [x] Kept tests in the existing Host array outcome test module; no new test file.
- [ ] CI validation pending; this regression has not yet been confirmed by Actions.
- Progress: object-bearing snapshot/compensation cleanup regression committed; runtime validation outstanding.
- Next: inspect any test failures and continue with release-failure injection during replacement of object-bearing Host values, ensuring the adapter's failed-release ownership contract is explicit.

## Follow-up — Host replacement with transient object Release failure

- [x] Extended the existing object-bearing Host array fixture with a one-shot object Release failure and explicit attempt/success accounting.
- [x] Added `TestHostArrayReplacementRetainsOldObjectGraphWhenReleaseFails`: a rejected replacement leaves the old Host property and its failed object-reference leaf owned by the Host; the replacement's temporary cloned graph is released.
- [x] Retried the replacement and verified the retained old lease is released exactly once, the new Host value remains owned until teardown, and all object-reference clones are eventually balanced by successful releases.
- [x] Kept the regression in `host_array_transaction_outcome_test.go`; no new test file.
- [ ] CI validation pending; check Actions after the latest commit and do not infer success from pending/cancelled runs.
- Progress: transient Host Release retry ownership regression committed; runtime validation outstanding.
- Next: inspect Windows/Unix CI and any failures; then cover Host replacement where multiple object leaves fail independently during one old-value cleanup, reusing the same test module.

## Follow-up — independent failed object leaves during Host replacement

- [x] Extended the shared object-reference fixture with stable leaf identities and independent one-shot Release failures.
- [x] Updated the existing object-bearing Host array fixture to contain distinct object references in the array default and materialized elements.
- [x] Added `TestHostArrayReplacementRetriesEveryFailedObjectLeafIndependently`, injecting failures in two separate leaves during one old-value replacement cleanup.
- [x] Verified both failed leaves remain retryable, already released siblings are not released again, the next replacement succeeds, and all leases balance after teardown.
- [x] Reused `host_array_transaction_outcome_test.go`; no additional test file.
- [ ] CI validation pending; latest Actions run must be checked before reporting validation.
- Progress: multi-leaf independent Release retry regression committed; runtime validation outstanding.
- Next: review CI feedback and inspect whether nested UDT/array cleanup uses the same per-leaf retry guarantees under Host replacement.


## Follow-up — nested UDT/array Host replacement cleanup audit

- [x] Trace the shared Host replacement cleanup path for object-bearing values through `CloneOwnedObjectReferences` and `CloseOwnedObjectReferences`; cleanup traverses the complete owned value graph rather than treating a UDT or array container as a single opaque leaf.
- [x] Verify existing grouped regressions cover both nesting directions: arrays containing UDTs with direct and nested-array object fields, and UDT properties containing nested arrays.
- [x] Verify the regressions inject independent transient Release failures in distinct leaves, retain the previous Host value after rejected replacement, retry on the next replacement, avoid releasing successful siblings twice, and balance all leases at teardown.
- [x] Keep the coverage in the existing `internal/interpreter/host_array_transaction_outcome_test.go`; no new test file.
- [ ] Execute focused interpreter tests, Linux full/race/Vet, and Windows native Automation CI; source-level audit is not a test pass.
- Progress: both graph nesting directions and multi-leaf retry behavior are already covered; no additional code change was justified by this audit. Runtime/CI validation remains pending.
