# Development Log: Context-Owned Class Instance Teardown

Date: 2026-12-06

## Scope

Extend `EvaluationContext.Close()` from environment cleanup to deterministic disposal of GoVBA class instances constructed by that context.

## Changes

- Added a context-owned class-instance registry. Instances are registered immediately after allocation, before field initialization, so partially constructed objects whose cleanup fails remain discoverable.
- Successful disposal unregisters the instance. Failed COM releases leave the instance and failed Environment attached for a later Close retry.
- Context shutdown processes instances in reverse construction order before closing project files and module/project environments. This allows `Class_Terminate` to use the context's still-live module variables and file handles.
- Added a scoped teardown execution depth. Internal interpreter execution invoked by `Class_Terminate` can pass lifecycle guards during the callback; the context remains sealed outside that window.
- Added `terminationDone` so `Class_Terminate` is consumed exactly once, even if the callback errors or subsequent Environment cleanup fails. Retrying disposal does not repeat user code.

## Tests added

- `TestEvaluationContextCloseTerminatesTrackedClassInstancesOnce`
- `TestClassTerminateIsNotRepeatedWhenEnvironmentCleanupRetries`

These tests use a registered built-in callback to observe lifecycle execution and an injected COM Release failure to exercise retry behavior.

## Ownership limits

Only instances created by the current EvaluationContext are tracked. Objects created by another context, returned from an external project, or held by an external host remain owned by their respective context/host and are not recursively disposed.

## Validation status

The source changes and tests are committed, but the available GitHub Actions API has not exposed usable job logs. Run Go 1.23 formatting, unit tests, race tests, and vet before considering the work validated.

## Follow-up hardening

- New class construction is explicitly rejected after teardown begins, including during the temporary `Class_Terminate` execution window. Existing instances may run termination code, but cannot create more instances that would escape the shutdown snapshot.
- The context lifecycle integration test attempts to construct a child class from the termination callback and asserts `ErrEvaluationContextClosed`.

## Follow-up: release ownership boundary

- `EvaluationContext.ReleaseObject` now checks that the class instance belongs to the calling context before disposing it. A context cannot release an instance owned by a different project/context.
- Added tests for explicit release unregistering, context isolation during `Close`, and rejection of cross-context release.
- This deliberately leaves cross-project object lifetime with the context that constructed the instance. It avoids accidental disposal of borrowed objects; a later object-reference-counting design can define explicit transfer/retention semantics.

## Stable teardown iteration

The context close path snapshots the registered instances before invoking any user termination code. A termination callback may explicitly release a peer instance, mutating the live registry; snapshot iteration ensures every originally owned instance is visited and avoids index shifts. Regression coverage: `TestContextCloseUsesStableSnapshotWhenTerminationReleasesPeer`.

## VBA class object reference leases

The runtime now distinguishes a borrowed Variant copy from an independently owned object reference. The `ObjectReferenceOwner` / `ObjectReferenceLease` contract is used by `CloneOwnedObjectReferences`; `Variant.Clone` deliberately drops lease ownership. `classInstance` increments its count for each lease and disposes only after the final lease is released. A failed final disposal can be retried using the same lease without decrementing twice. Nested arrays and UDTs are traversed in-place during cleanup so borrowed accessor clones do not erase lease metadata.

Tests added: `TestClassInstanceObjectReferencesDisposeAfterLastOwnedLease`, `TestClassInstanceReferenceLeaseRetriesFailedFinalDisposal`, and `TestNestedArrayObjectLeaseReleasesClassInstanceReference`.

Important: this is the first interpreter-owned class object lease implementation. The existing raw value returned directly by `Evaluate(New ...)` remains an unleased host-facing handle; callers that store a value through Environment storage get leases, while callers retaining raw host Variants must still use the explicit context release/ownership contract. Cross-project and cyclic-reference policy remains a follow-up.

Reentrancy hardening: `classInstanceReferenceLease.Close` no longer holds its lease mutex while invoking disposal. This matters for self-referential fields: closing the final lease can close the instance environment, which releases that same lease recursively. Regression coverage: `TestContextCloseReleasesSelfReferenceWithoutReentrantDeadlock`.

Array ownership hardening: owned array defaults must retain their lease metadata; the owned clone path now stores the retained default directly, and recursive close traverses the backing default value. Tests cover both allocated elements and unallocated object-valued defaults. Temporary object references are permitted only inside the scoped context-shutdown `Class_Terminate` execution window; a normal final-reference termination cannot resurrect the object.

## Array element replacement ownership

`SetArrayAt` previously used a borrowed `Clone` for the incoming element and overwrote the old slot without releasing its owned lease. It now retains the incoming object reference before committing and releases the previous slot only when the slot carries ownership metadata. The runtime marks independently cloned COM wrappers with `objectOwned`; ordinary `Variant.Clone` strips this marker just as it strips object leases. Regression test `TestArrayElementReplacementTransfersClassObjectLeases` verifies that replacing an array element does not dispose the old object while its declared default still owns a reference, and that closing the array releases both old and new object references.

## ReDim object-reference ownership

`Variant.ReDim` now builds an owned destination array. It retains the element default and each initialized slot independently; Preserve copies source elements from backing storage, performs declared-type coercion, obtains a new lease before replacing the destination slot, and releases the displaced default slot. Failed construction closes all partially retained references and joins cleanup errors. `executeReDim` releases temporary ownership held by the ReDim result and staging cell after capturing a borrowed pending snapshot, leaving the original variable as the owner until commit. Regression test: `TestReDimPreserveRetainsClassObjectReferencesIndependently` (growth, shrink, source release, destination release).

Borrowed host object safety: `CloseOwnedObjectReferences` now calls `Close` only when the Variant carries an explicit lease or the `objectOwned` marker. A plain borrowed host object is never closed as a side effect of cleaning up a containing staging value. Regression test: `TestCloseOwnedObjectReferencesDoesNotCloseBorrowedHostObject`.

## Temporary ByRef property argument ownership

Host-supplied ByRef class-member arguments use detached temporary variable cells when no caller reference is supplied. These cells are now marked as temporary. After `invokeBound` completes, it releases any object references assigned into those cells; caller-backed aliases are not touched. Failed cleanup is retained on the class instance and retried during `finishDispose`, preventing the instance from being considered disposed while temporary argument references remain. Regression test: `TestTemporaryByRefPropertyArgumentReleasesAssignedObject`.

Retry coverage: `TestTemporaryByRefArgumentCleanupRetriesFailedFinalRelease` verifies that a failed final release remains attached to the owner instance, can be retried, and does not execute the one-shot `Class_Terminate` callback twice.
