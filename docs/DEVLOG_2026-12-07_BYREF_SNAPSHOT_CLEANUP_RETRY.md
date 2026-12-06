# Owned ByRef snapshot cleanup retry

Date: 2026-12-07

## Problem

`AutomationValue.Validate` and `AutomationValueToVariant` read independently owned snapshots from `AutomationOwnedReferenceCell`. They attempted to close those snapshots when validation or recursive conversion failed, and propagated the Release error. However, if Release itself failed, the snapshot owner was no longer reachable from the cell, so the failure could not be retried during later teardown.

## Change

- Added `AutomationOwnedReferenceCell.closeSnapshot` to adopt the already-owned snapshot without cloning it, close it outside `cell.mu`, and retain the owner in `cell.pending` if Release fails.
- Added `closeAutomationReferenceSnapshot` as the ownership-aware cleanup boundary. Plain borrowed references retain their previous direct cleanup behavior.
- Routed all five ByRef snapshot cleanup sites in validation and conversion through that boundary.
- Added `TestAutomationValueToVariantRetainsFailedOwnedByRefArraySnapshotCleanup`, which combines nested SAFEARRAY conversion failure, a transient snapshot Release failure, explicit retry, idempotent second retry, and independent source-cell cleanup.

## Commits

- Cell ownership handoff: `f7e3a9a8848ea83b4863cf04114723f862a36f52`
- ByRef conversion routing: `9cdae3d47cfc3454d334663ffa667566e15e1b15`
- Regression test: `3dd52fdfd231f01a4725bf1097a3b354f1766fde`

## Validation

No local Go toolchain was available in this session. The changes have not been verified by `gofmt`, `go test ./...`, `go test -race ./...`, or `go vet ./...`. A GitHub Actions run must expose actual runner steps and logs before any pass is claimed.
