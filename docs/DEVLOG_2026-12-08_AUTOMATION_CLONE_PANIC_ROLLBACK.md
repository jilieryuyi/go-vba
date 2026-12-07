# 2026-12-08 — Automation clone panic rollback

## Problem

`CloneOwnedAutomationValue` called provider-supplied `CloneAutomationObjectReference` methods directly. A provider panic unwound the traversal before the function's normal rollback block ran. Earlier successful AddRef/clone operations in the same traversal could therefore be abandoned. When called through `AutomationOwnedValue.snapshotPinned`, the panic also bypassed its normal `finishSnapshot` path, leaving the source owner's active snapshot pin unbalanced.

## Change

- Wrapped the recursive clone traversal in a narrow panic boundary.
- Convert a provider panic into a clone error and preserve an error-valued panic with `%w`, so `errors.Is` continues to identify the original cause.
- Let the existing rollback path release all references acquired before the panic in reverse order.
- Preserve failed rollback Release operations in `AutomationCloneError.Cleanup`, with the existing retry API.

The boundary is deliberately around the clone traversal only; it does not hide panics from unrelated transaction code.

## Regression coverage

- `TestCloneOwnedAutomationValueRollsBackEarlierReferencesWhenLaterClonePanics`: the second array element panics after the first has been cloned; the first clone's rollback Release fails once; the original panic remains discoverable; retry completes and is idempotent.
- `TestAutomationOwnedReferenceBeginReleasesSnapshotPinAfterClonePanic`: a Begin-time snapshot clone panics; the error retains the panic cause; closing the source cell proves the snapshot pin was balanced and the original owner is released.

## Verification

Production commit: `9e28b708dcf5733e463b3c686b72ba6d1d9e349e`; formatting correction: `0857300b3f94336466bfab2cdfa1bf51b7e023f4`; regression commits: `e4172e5d65a8a07c733c069f4cce431c8bc0dabf` and `70348a04ea346425b9d1beb0ff77f64711cccdb7`.

No local Go toolchain was run. GitHub Actions run `47864618089` was queued when this record was written; compilation and tests are not yet verified.
