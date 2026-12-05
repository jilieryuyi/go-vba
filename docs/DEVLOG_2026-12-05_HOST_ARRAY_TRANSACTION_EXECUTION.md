# 2026-12-05 — Host array transaction execution

## Delivered

Extended both the internal runtime and public Go API transaction protocols with an optional array capability:

- `runtime.HostArgumentArrayTransaction`
- `ReadArray(ctx, location)` returns the array value and complete declaration/storage metadata from one transaction snapshot.
- `StageArray(ctx, location, value, metadata)` stages the array value and metadata as one logical replacement.
- Existing scalar-only Host transaction implementations remain source-compatible because the array contract is optional.
- Public adapters bridge `HostArgumentArrayTransaction` values and metadata without exposing internal runtime types. Array references with transaction descriptors now derive their canonical alias/storage identity from the cached transaction descriptor; optional leases are preserved only when actually implemented.

The interpreter now routes Host array ByRef arguments through the transaction when a transaction descriptor is present:

1. Existing array declaration preflight validates the Host metadata contract.
2. The transaction reads the value and metadata together.
3. The interpreter verifies the transactional metadata agrees with the declaration preflight and validates the array snapshot.
4. VBA executes against the normal array reference cell, preserving existing ReDim / ReDim Preserve / Erase semantics.
5. Before commit, the interpreter derives the new bounds from the staged array, validates the resulting metadata, and calls StageArray.
6. Scalar and array stages share the same Commit / Rollback / Close boundary.

A transaction that does not implement the optional array capability is rejected when an array ByRef argument attempts to use it; the opened transaction is rolled back and closed. No scalar Stage or legacy array Write fallback is used for that array.

## Regression coverage

- A ReDim Preserve operation updates the Host array value and metadata together in one transaction.
- A failed transaction Commit rolls back both the array value and its metadata.
- StageArray failure triggers Rollback and Close without publishing either array value or metadata.
- Mixed scalar and array ByRef arguments share one Begin / Commit / Rollback / Close lifecycle.
- The public adapter bridge preserves array value, metadata, canonical identity, and opaque location handles.
- Existing scalar transaction tests continue to exercise the scalar-only path.

## Contract requirements

- The coordinator's Begin snapshot must cover the complete declared location set.
- ReadArray must return the array value and metadata from the same logical snapshot.
- StageArray must stage both as one record.
- Commit must publish all scalar and array records or none; Rollback must discard all staged records.
- Array metadata is validated after ReDim / ReDim Preserve / Erase by deriving its Bounds from the resulting array value. Element declaration identity and other declaration metadata are preserved from the transaction snapshot.

## Remaining work

- Extend transactional alias-wrapper coverage to duplicate descriptors with independently supplied opaque handles, and verify one canonical location per storage identity.
- Add panic injection for ReadArray / StageArray and cleanup methods, in addition to the error-return paths now covered.
- Verify with Go 1.23 formatting, targeted tests, the complete test suite, and vet. The current Actions failures have been occurring before runner allocation (runner_id=0, no steps), so they do not constitute source-level test results.


## Context-aware invocation follow-up

Added `EvaluationContext.InvokePublicProcedureWithHostArgumentsContext` while retaining the original context-free method as a compatibility wrapper.

- The caller context is passed to transaction Begin, scalar/array Read, scalar/array Stage, and Commit.
- An already-canceled context is rejected before opening a transaction.
- If cancellation occurs after staging, Commit receives the canceled context and the invocation enters the normal rollback path.
- Rollback uses `context.WithoutCancel` while retaining context values, so cancellation does not prevent cleanup. Close remains unconditional and context-free under the transaction interface.
- Regression tests cover context-value propagation, pre-canceled invocation, and cancellation between Stage and Commit with successful detached rollback.

The context-aware entry point is also exposed publicly as `Session.InvokePublicProcedureWithHostArgumentsContext`. It forwards the same context into the interpreter without duplicating transaction handling; an external-package regression test verifies that public callers' context values reach Begin / Read / Stage / Commit.

## Transaction failure-path coverage follow-up

Added regression coverage for scalar transaction Read failures, array transaction ReadArray failures, and combined Stage / Rollback / Close errors.

- Read failure must prevent VBA execution and Commit, then invoke Rollback and Close.
- ReadArray failure must leave the Host array value and bounds metadata unchanged, then invoke Rollback and Close.
- When Stage fails and both Rollback and Close also fail, the returned error preserves all three causes through `errors.Is`; cleanup still attempts Close after Rollback fails.
- Existing alias-wrapper tests already exercise repeated references and one-time write-back for typed and array aliases; remaining alias work is focused on transactional descriptor canonicalization and duplicate location handles.

## Alias descriptor canonicalization and panic recovery follow-up

- Transaction descriptors are now consumed in ascending input-argument order. For aliased identities, the first argument supplies the canonical opaque location handle; identity sorting remains stable for the Begin location set.
- Every aliased input index is routed through the same canonical location descriptor declared to Begin. This avoids a mismatch where Begin declares one handle but a later Read / Stage uses another wrapper's handle for the same identity.
- Added a regression test with repeated identity descriptors and distinct opaque handles. It verifies one location per identity, deterministic first-argument selection, and canonical-handle reuse by all aliases.
- Added panic injection for StageArray, Rollback, and Close. The regression test verifies all panic causes remain visible and cleanup continues through Close after Rollback panics.
- These changes are committed, but CI still needs an allocated runner before Go formatting, compilation, tests, and vet can be considered verified.

## Alias wrapper handle validation correction

A follow-up review found that the descriptor preflight still rejected repeated storage identities when their wrapper-specific opaque handles differed. That made the deterministic canonical-handle selection in Begin unreachable for a real invocation, even though the lower-level Begin test passed.

- Removed the contradictory preflight rejection. Storage identity remains the alias key; coordinator and domain consistency checks remain mandatory.
- The transaction scope continues to route every alias through the canonical location selected by the first input argument.
- Added an end-to-end interpreter invocation test with two ByRef wrappers for one Host cell and distinct opaque handles. It verifies that Begin receives one canonical handle and the aliased mutation commits once through one transaction.
- The test is committed but has not yet been run in a functioning CI runner.

## Atomic dynamic-array Erase coverage

- Added an end-to-end Host transaction test for a two-dimensional dynamic Long array passed ByRef and erased inside VBA.
- The test checks that the transaction commits the array value and declaration metadata together: the stored array remains an Array Variant but becomes unallocated, bounds become empty, Fixed remains false, and the Long element default is preserved.
- It also checks the returned ByRef value and transaction lifecycle (one Begin, one Commit, no Rollback, one Close).
- This is regression coverage for the existing interpreter Erase implementation; it does not claim new Erase semantics for fixed arrays or multi-target Erase.

## Atomic fixed-array Erase coverage

- Added an end-to-end Host transaction regression test for a two-dimensional fixed Long array passed ByRef and erased by VBA.
- Unlike a dynamic array, a fixed array must remain allocated and retain every inclusive bound after Erase; each element is reset to its declared default.
- The test verifies both array contents and Host metadata, plus the returned ByRef value and the single Begin/Commit/Close transaction lifecycle.
- Together with the dynamic-array Erase test, this covers the distinct fixed/dynamic storage outcomes without conflating their metadata.
