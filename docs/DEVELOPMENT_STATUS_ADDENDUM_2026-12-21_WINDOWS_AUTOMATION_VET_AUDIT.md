# 2026-12-21 — Windows Automation vet audit continuation

## Scope and current checkpoint

- Target branch: `main`.
- HEAD inspected: `bf4c0238c3e673b5947cb2bbef21336c3207bb32`.
- Latest push run for this HEAD: [Actions run #26545](https://github.com/jilieryuyi/go-vba/actions/runs/50701777641), run ID `50701777641`; both Linux and Windows jobs were queued at inspection time. No result is claimed.
- Previous diagnostic run: [Actions run #26538](https://github.com/jilieryuyi/go-vba/actions/runs/50701340048). Its Windows job log contains 417 `possible misuse of unsafe.Pointer` diagnostics spanning 28 Windows-specific files (11 production files and 17 test files). The Linux job was still running when inspected.
- The earlier seven-site cleanup in `automation_variant_windows_test.go` remains a completed, narrowly scoped repair; it did not resolve the broader subsystem findings.
- Do not disable `unsafeptr`, suppress vet, or replace ABI pointers with fabricated values merely to make CI green.

## Incremental plan

- [x] A1 — Extract all 417 diagnostics and inventory them by file/subsystem; see [the detailed per-file inventory](DEVELOPMENT_STATUS_ADDENDUM_2026-12-21_WINDOWS_UNSAFEPTR_INVENTORY.md). Per-site ownership classification remains open for A2–A4.
- [ ] A2 — Audit SAFEARRAY construction, decoding, copy, and cleanup paths; replace only conversions for which a lifetime-safe typed pointer/reference can be retained. Extend the existing SAFEARRAY module test files.
- [ ] A3 — Audit VARIANT, BYREF, and argument-marshalling paths; preserve native layout, aliasing, and ownership semantics. Extend existing module tests.
- [ ] A4 — Audit dispatch, Invoke, event-sink, and marshalled-interface paths; distinguish pointer identity from integer handles and retain owners across callbacks.
- [ ] A5 — Run Windows formatting, native tests, and vet after each coherent subsystem batch; then run Linux tests/race/vet and Windows amd64/arm64 cross-compilation. Record actual job steps and logs.

Progress: 1/5 audit/remediation work packages complete (20%); diagnostic extraction and per-file inventory are complete, while per-site semantic classification and code remediation remain open. The earlier seven-site VARIANT test cleanup is historical completed work and is not counted as completion of these five new packages.

## Current implementation continuation

- LP-03 / LP-06 Byte Variant-array round-trip coverage was added to the existing `internal/interpreter/vba_binary_codec_test.go`; no new test file was created.
- Focused and full test execution for that regression remain unverified until Actions provides a completed run or a local test environment is available.
- After the compile/test baseline and pointer audit progress, continue the planned UDT member/array shapes, Get/Put cursor accounting, and failure-atomicity coverage. Keep tests in their existing module files.

## Validation rule

A queued or in-progress run is not a pass. A job-level green result is not a full workflow pass if the final enforcement step fails. Record Linux and Windows results independently, including formatting, tests, race, vet, and cross-compilation stages where applicable.


## A3 continuation — transactional ByRef VARIANT replacement

- Checkpoint HEAD: 6d02f7c2cc78b34110b057f727c2af20e0a0dbd6.
- [x] Found a failure-atomicity gap in non-array VT_BYREF|VT_VARIANT replacement: the existing cell was cleared before the replacement had been marshalled.
- [x] Stage the replacement in a temporary native VARIANT and register its cleanup in the existing call resource scope before touching the original cell.
- [x] Hold a scope-use lease through staging, original-cell clear, transfer into the caller cell, and temporary cleanup; failed original VariantClear leaves the old cell intact and the staged replacement scope-owned.
- [x] Add two regressions in the existing automation_byref_windows_test.go for marshal failure and failed original-cell clear/retained cleanup; no new test file.
- [ ] Verify Windows amd64 compile/native tests/Vet and Linux suite. Latest run [#50708849102](https://github.com/jilieryuyi/go-vba/actions/runs/50708849102) for the checkpoint HEAD is queued; no job steps have started and no pass is claimed.
- Commits: d652a404e12a5737699fe0ef8acf96bb5b8aefd6, b65ac57e84091d56621e7cd16c271e8b540fc142, 80d05574cd66353ea817100832c834b592995a78, 6d02f7c2cc78b34110b057f727c2af20e0a0dbd6.
- Status: A3 implementation/regression authoring increment complete; validation remains pending. A2/A3/A4 remain in progress and A5 remains pending.


## 2026-12-21 — BYREF Sync and output initialization scope leases

- [x] NativeAutomationByRefArgument.Sync now holds a resource-scope use lease across native read, cell publication, and caller writeback.
- [x] InitializeOutput now holds a use lease before reading its storage pointer and through BSTR/interface/SAFEARRAY/VARIANT cleanup.
- [x] Added regression coverage in the existing automation_byref_windows_test.go proving Sync and InitializeOutput reject a scope after Close is requested.
- [ ] Windows amd64 BYREF tests, Windows native Automation/Vet, and Linux full suite remain unverified; Actions are queued.
- Commits: de9e366e82f21be373d9940cf1383c4a986bed0b, 5fcdac6b5a826a1a4c375a3aa8f265d94d091bac, 6cf65dfe6bd0e23fc704fb1f22e5023e73527b71.


## 2026-12-21 — Native DISPPARAMS construction lease

- [x] BuildNativeAutomationDispatchParameters now holds a resource-scope use lease across all BYREF cell and VARIANTARG buffer construction and transaction registration.
- [x] Added TestBuildNativeDISPPARAMSRejectsClosingScope to the existing Windows Dispatch test file.
- [ ] Windows amd64 focused tests/native Automation/Vet and Linux full suite are not yet validated; Actions status is checked against the latest main HEAD.
- Commits: d148d8c8dc05ac2986bfc996a3f183eabce6dffc, 7280dc1e0b0a08062bb273b8a551e43b6ccb2ada, fe2970d22e36a054a72122d25c0b4aa54daa8818.


## 2026-12-21 — Batched DISPPARAMS ByRef synchronization lease

- [x] NativeAutomationDispatchParameters now retains its owning resource scope.
- [x] SyncByReferences holds a scope-use lease across native reads, transactional cell publication, external cell writes, and caller writeback callbacks.
- [x] Added TestNativeDISPPARAMSByRefSyncRejectsClosingScope in the existing automation_dispatch_windows_test.go.
- [ ] Windows amd64 focused tests/native Automation/Vet and Linux full suite remain unverified; check Actions against the latest main HEAD.
- Commits: ee3ac47a518ec16f9cb6c11f0e23cc0c61cbde2d, 2f7e6fc6153b159e0fd12a90716185433f28575f.


## 2026-12-21 — DISPPARAMS transaction serialization

- [x] Serialize SyncByReferences and CloseTransactions using a per-instance mutex to prevent concurrent transaction commit/rollback from mutating shared transaction state simultaneously.
- [x] Protect ByRefStatus snapshots with the same mutex.
- [x] Add TestNativeDISPPARAMSTransactionOperationsSerialize in the existing Dispatch test file.
- [ ] Windows amd64 focused tests/native Automation/Vet and Linux full suite remain unverified.
- Commits: a1fcf796693efaa0d3f9ead78fb3accb96eb46bc, c289d881a8c030a9bbd8948e6cf1be0601f152da.


## 2026-12-21 — SAFEARRAY construction scope lease

- [x] BuildNativeAutomationSafeArray holds a scope-use lease over native descriptor allocation, recursive nested array creation, temporary VARIANT ownership registration/cleanup, and completion.
- [x] Added TestBuildNativeAutomationSafeArrayRejectsClosingScopeBeforeAllocation to the existing SAFEARRAY test file; verifies no SafeArrayCreate call occurs after Close starts.
- [ ] Windows amd64 SAFEARRAY/Automation/Vet and Linux full suite remain unverified.
- Commits: 6cc80f632abb3d3fcdea3baede182d426b713862, 555997f56a6ed9880ab6731111da5c140a326b21.


## 2026-12-21 — SAFEARRAY COM reference rollback

- [x] Added TestBuildNativeAutomationSafeArrayPutFailureReleasesTemporaryCOMReference to the existing SAFEARRAY Windows test file.
- [x] The test verifies failed SafeArrayPutElement balances the temporary VT_DISPATCH AddRef through VariantClear, defers descriptor destruction to scope cleanup, and leaves the original COM reference independently owned.
- [ ] Windows amd64 SAFEARRAY/Automation/Vet and Linux full suite remain unverified.
- Commit: 585fb6be61a612fab3d5ea8ae175f58106e1983d.


## 2026-12-21 — SAFEARRAY VT_UNKNOWN VariantClear retry

- [x] Added TestBuildNativeAutomationSafeArrayRetriesFailedUnknownVariantClear to the existing SAFEARRAY Windows test file.
- [x] Injected the first VariantClear failure after a successful array copy; verified scope cleanup retries the retained temporary VARIANT before destroying the SAFEARRAY.
- [x] Verified exact AddRef/Release balance for temporary, array-owned, and original IUnknown references.
- [ ] Windows amd64 runtime validation and Linux suite remain unverified; latest GitHub Actions runs are queued.
- Commit: 67d52392b1ca37a4ab6bfdea30b6494ad74299e5.


## 2026-12-21 — SAFEARRAY TransferToVariant ownership handoff

- [x] Added TestNativeAutomationSafeArrayTransferHandsOffDestructionToVariantClear in the existing SAFEARRAY Windows test file.
- [x] Verified the transferred VARIANT's VariantClear is the sole destruction path; later scope.Close and wrapper.Close do not destroy the SAFEARRAY again.
- [ ] Runtime validation remains pending because the latest GitHub Actions runs are queued.
- Commit: 2fae5850660450381618da0e83023094afc7686e.


## 2026-12-21 — SAFEARRAY dependency-preserving ownership transfer

- [x] Added `TestNativeAutomationSafeArrayTransferRejectsDependencyLinkedResource` to the existing `automation_safearray_windows_test.go`; no new test file.
- [x] Covered the resource-scope dependency invariant: a SAFEARRAY cleanup resource referenced by another registered cleanup cannot be disowned independently during `TransferToVariant`.
- [x] Verified rejected transfer preserves the native pointer and does not destroy it; subsequent scope cleanup destroys the SAFEARRAY and runs the dependent cleanup exactly once.
- [ ] Windows amd64 focused/native Automation/Vet and Linux full-suite validation remain pending.
- Commit: `1e38488d443a37ef5abcc9fb360c99689a7902af`.
- Latest push validation is tracked separately against the current main HEAD; queued jobs are not counted as passes.


## 2026-12-21 — SAFEARRAY transfer rejects active scope leases

- [x] Added `TestNativeAutomationSafeArrayTransferRejectsActiveScopeUse` to the existing `automation_safearray_windows_test.go`.
- [x] Verified `TransferToVariant` is rejected while the owning scope has an active use lease, preserving the pointer, resource registration, and zero-destroy invariant.
- [x] Verified the transfer succeeds after lease release and the subsequent scope close does not destroy the transferred SAFEARRAY.
- [ ] Windows amd64 native Automation/Vet and Linux full-suite validation remain pending; latest Actions runs are queued.
- Commit: `e0d0f51cd8385ebcf9289d770f2c94d18ad6cfa1`.


## 2026-12-21 — Nested SAFEARRAY construction scope isolation

- [x] Fixed nested SAFEARRAY construction attempting `TransferToVariant` while the parent construction scope has an active use lease. The scope correctly rejects independent disown during active use; nested descriptors now use a short-lived child scope.
- [x] After transfer, the temporary VARIANT becomes the sole owner; the child scope is empty and closed. If child-scope close unexpectedly fails, the temporary VARIANT cleanup is retained by the parent scope for retry.
- [x] Reused existing nested-array, three-level ownership-order, and failure-cleanup tests in `automation_safearray_windows_test.go`; no test file was added.
- [ ] Windows amd64 focused SAFEARRAY tests/native Automation/Vet and Linux full-suite validation remain pending; Actions runs are queued.
- Commits: `2c06f04d454d53067ce75ee632a16d9ed71a6427`, `a195a5ef81350711ab1c39fb97ce9f0851f357b2`.


## 2026-12-21 — BYREF SAFEARRAY child-scope transfer

- [x] Found the same active-parent-lease/disown conflict in BYREF SAFEARRAY marshalling: initial ByRef construction and VARIANT replacement hold a parent scope lease while trying to transfer an array owned by that same scope.
- [x] Direct SAFEARRAY ByRef cells now construct/transfer through a short-lived child scope.
- [x] VT_VARIANT array replacement now constructs and transfers in a child scope, registers the staged temporary VARIANT cleanup, and only then clears/replaces the original cell. A failed original VariantClear retains the replacement for scope cleanup/retry.
- [x] Existing initial-array and transactional-replacement tests cover the affected paths; no new test file was added.
- [ ] Windows amd64 native Automation/Vet and Linux full-suite validation remain pending; Actions runs are queued.
- Commit: `de61b614f5c6e63cbc9c89175e92c62fa7b53451`.


## 2026-12-21 — VARIANTARG buffer build lease

- [x] Closed a concurrency window where a parent scope could be closed after a SAFEARRAY argument was built but before it was transferred into its VARIANTARG slot.
- [x] The full buffer build now holds a parent scope lease; each SAFEARRAY is staged in an isolated child scope and transferred before the parent lease is released.
- [x] Child-scope cleanup is attempted on build/transfer errors. If transfer succeeded but child-scope close reports an error, the staged pointer is retained in the partially initialized VARIANTARG buffer for its existing retryable VariantClear path.
- [x] Reused the existing VARIANTARG buffer partial-build, SAFEARRAY cleanup, and concurrent Clear/Close tests; no test file added.
- [ ] Windows amd64 native Automation/Vet and Linux full-suite checks remain pending until Actions runners execute.
- Commits: `d32d73142476af6d329923e4ec3af5c858a464bd`, `1a606bec7ea9ce28e26544ed75fcdae46810b5a9`.


## 2026-12-21 — VARIANTARG build/close concurrency regression

- [x] Audited VT_DISPATCH and VT_UNKNOWN marshalling: the VARIANTARG owns one AddRef'd copy, VariantClear releases that copy, and the source reference remains independently owned; existing tests assert the expected reference counts.
- [x] Added `TestNativeAutomationVariantArgBufferBuildLeaseBlocksConcurrentScopeClose` to the existing Windows VARIANT test file. It blocks AddRef mid-build, races scope Close, then verifies Close waits for the lease and performs exactly one VariantClear/Release after registration.
- [ ] Windows amd64 native tests/Vet and Linux full-suite validation remain pending CI execution.
- Commit: `5f9f4d0e82d9f4a0d04d360ad04aa395f1727a87`.


## 2026-12-21 — Native BYREF operation serialization

- [x] Serialized `Sync`, direct `Close`, and `InitializeOutput` per `NativeAutomationByRefArgument` instance with a short-held operation gate.
- [x] Kept COM and caller writeback callbacks outside the mutex. Reentrant cleanup now receives `ErrAutomationResourceCleanupInProgress` rather than racing pending-value/storage state.
- [x] Added `TestNativeAutomationByRefSyncRejectsReentrantClose` to the existing BYREF test file; it verifies reentrant Close cannot free storage during Sync and normal scope cleanup still succeeds.
- [ ] Windows amd64 native tests/Vet and Linux full-suite validation remain pending CI execution.
- Implementation: `21dd028b5dc852dbca2cdd3d83774e2766e89db2`.
- Regression test: `92a147216c006e2f62a9167b36068067bab59054`.


## 2026-12-21 — Failed recursive SAFEARRAY scope cleanup

- [x] Closed the local child resource scope when recursive SAFEARRAY construction fails, preventing its partially built descriptor and temporary resources from becoming unreachable.
- [x] If child-scope Close itself fails, registered the child Close retry with the still-leased parent scope so nested destruction remains retryable and ordered before parent destruction.
- [x] Added `TestBuildNativeAutomationSafeArrayRetainsFailedNestedScopeCleanup` to the existing SAFEARRAY Windows test file. It injects nested PutElement and first Destroy failures, then checks nested retry precedes outer destruction and repeated Close is idempotent.
- [ ] Windows amd64 native tests/Vet and Linux full-suite validation remain pending CI execution.
- Implementation: `2bf112b6ae697ead12652359272af444241659bb`, `e50d60f927093c51cfdd4e2473b663837eb0b006`.
- Regression test: `c2b21b10cfa1abfacd96f5870257cd7eeb131903`.


## 2026-12-21 — BYREF Sync/scope.Close operation ordering

- [x] Moved the BYREF scope-use lease to the public Sync wrapper and arranged deferred releases so the per-instance operation gate is released before the scope lease.
- [x] This prevents a waiting scope.Close from waking after the lease is dropped but before the operation gate is cleared, which previously could make its cleanup callback return cleanup-in-progress and require another Close attempt.
- [x] Added `TestNativeAutomationByRefSyncReleasesOperationBeforeScopeLease` to the existing BYREF Windows test file. It blocks in caller writeback, starts scope.Close concurrently, then verifies both Sync and scope cleanup complete.
- [ ] Windows amd64 native tests/Vet and Linux full-suite validation remain pending CI execution.
- Implementation: `80d9875b0efefc5926fd9780d6132beb6208ced1`.
- Regression test: `f0dbae5f87fd441576ed58aa765e9c2069db301d`.

## 2026-12-21 — ByRef BSTR typed-pointer provenance

- [x] Replaced the `uintptr` decode followed by `unsafe.Pointer(pointer)` in `NativeAutomationByRefArgument.readNative` with a typed load from the native BSTR pointer slot.
- [x] The slot is allocated and owned as native `BSTR*` storage; reading it as `*unsafe.Pointer` preserves pointer provenance and keeps the pointer live while `copyNativeBSTR` reads the counted payload.
- [x] Existing `TestNativeAutomationBSTRByRefReplacesPointerAndWritesBack` continues to cover a COM replacement BSTR, embedded NUL, Unicode, caller writeback, and cleanup in the same test file.
- [ ] Windows amd64 focused BYREF tests, Windows native Automation/Vet/checkptr, Linux full/race/Vet, and Windows amd64/arm64 cross-compilation remain unverified until Actions allocates jobs.
