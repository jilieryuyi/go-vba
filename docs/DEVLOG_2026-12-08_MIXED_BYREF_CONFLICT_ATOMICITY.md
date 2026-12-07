# 2026-12-08 — Mixed Automation ByRef conflict atomicity

## Change

Added regression coverage for `commitAutomationByRefTransactions`, the existing coordinator that publishes ordinary `AutomationReferenceCell` and ownership-aware `AutomationOwnedReferenceCell` updates under one validation boundary. The test runs both conflict directions: an ordinary-cell version conflict and an owned-cell version conflict.

In either case, the stale transaction must fail without publishing the staged value from the other cell family. The externally written conflicting value/version remains visible, the unaffected family remains at its original value/version, and the owned transaction reports the conflicted terminal state.

This deliberately strengthens the contract around the existing mixed coordinator rather than introducing a second transaction abstraction.

## Regression test

- `TestAutomationMixedByRefConflictPreventsCrossFamilyPublication`
  - ordinary conflict must not publish owned staged data
  - owned conflict must not publish ordinary staged data

## Validation

The test and this log were committed. Go formatting, focused tests, full tests, race tests, vet, and Windows native Automation tests have not been executed locally. GitHub Actions must complete successfully before this change is considered verified.
