# 2026-12-08 — Dispatch ByRef borrowed-object cleanup boundary

## Finding

During `AutomationDispatchReferenceSet.WriteBack`, all destination values are read and converted before the first caller-storage write. The old preparation-failure path attempted to dispose already-converted values with `CloseAutomationVariantObjects`.

That disposal was incorrect for ordinary `AutomationReferenceCell` snapshots: `Read` returns a shallow Automation value copy, and `AutomationValueToVariant` exposes ordinary `VT_UNKNOWN`/`VT_DISPATCH` payloads as borrowed object views. Closing such a view can invoke `Close` on the caller's object even though the dispatch write-back set never acquired an independent COM reference.

## Change

- Added `automation_dispatch_reference_borrowed_object_cleanup_test.go`.
- The regression binds an owned-wrapper object as an ordinary dispatch reference, then makes a later cell malformed to force a preparation failure.
- It asserts no host writes occur, the set remains open/retryable, and the borrowed object is not closed.
- Removed the erroneous cleanup of borrowed converted values on preparation failure. Preparation has not started host writes, so discarding these borrowed views is correct.

## Ownership rule

A borrowed Automation snapshot must not be passed to `CloseAutomationVariantObjects` unless the caller has explicitly acquired independent ownership. Future conversion paths that do acquire resources must carry an explicit cleanup lease/owner rather than infer ownership from the dynamic object's interface set.

## Verification

The test and fix are committed to `main`. Execution remains pending; the repository's latest GitHub Actions runs have completed as failures without usable runner step details/logs. Do not report focused tests, full tests, race, vet, or Windows native Automation as passing until they run on a functioning runner.
