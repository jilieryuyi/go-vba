# 2026-12-07 — Automation ByRef cell cleanup retry order

## Defect

AutomationOwnedReferenceCell stores failed owned-value cleanup obligations in acquisition order. Its retry helper previously traversed that slice from oldest to newest, unlike the transaction cleanup path, which releases in strict reverse acquisition order.

A sequence of failed replacement, second replacement, and cell Close could therefore release A/B/C on retry instead of C/B/A.

## Change

- closeOwnedValueList now releases pending owners from the end of the acquisition-ordered slice.
- Failed owners are reversed back into acquisition order before they are returned to RetryCleanup, so merging with reentrant additions preserves the queue invariant.
- Added TestAutomationOwnedReferenceCellRetryCleanupUsesReverseAcquisitionOrder to cover three successive failures, retry order, queue drainage, and idempotent retry.

## Verification

The regression and implementation are committed to main. GitHub Actions must execute the Go test steps before this change can be described as verified. Recent workflow jobs have repeatedly failed before runner allocation; commit creation alone is not test evidence.
