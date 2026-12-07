# 2026-12-08 — Preflight ByRef destination lifetimes before writeback

## Change

`AutomationDispatchReferenceSet.WriteBack` now validates the lifecycle of every destination reference before invoking the first caller-storage `Write`.

Previously, validation happened immediately before each individual write. If an early destination was valid but a later destination had already expired, the adapter could publish the early value and then need compensating writes solely because the later destination was known to be unusable.

The new preflight pass:

- validates all bound destinations before any caller storage is mutated;
- returns a destination-indexed error when a lifecycle check fails;
- leaves the reference set open when preflight fails, because no write or compensation has occurred;
- retains the existing per-destination validation immediately before each actual write, since a destination can still expire after preflight;
- retains reverse-order compensation for failures that occur after publication begins.

This is a best-effort improvement, not a claim of cross-destination atomicity. A lifecycle can change between preflight and an individual write, and the `DispatchReference` interface does not expose a shared prepare/commit primitive.

## Regression coverage

Added `TestAutomationDispatchReferenceSetPreflightsAllLifecyclesBeforeWriteBack`:

- expires the second destination after binding;
- verifies preflight prevents writes to both destinations;
- verifies the set remains usable after a preflight-only failure;
- restores the destination and verifies a subsequent WriteBack succeeds.

## Validation

The source and regression test were committed. Go formatting, focused tests, full tests, race detection, vet, and Windows native Automation execution have not been run in this environment. CI results must be checked independently; a queued or runner-allocation-failed job is not a passing test.
