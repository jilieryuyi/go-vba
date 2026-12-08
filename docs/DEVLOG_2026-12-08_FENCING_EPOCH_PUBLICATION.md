# Fencing epoch publication and exact-owner transition validation

Date: 2026-12-08

## Problem

A review of the fencing-epoch conformance matrix found two inconsistent checks in the in-memory and WAL-backed operation registries:

- `AdvanceFencingEpoch` rejected every epoch different from the currently persisted epoch. That made a newly acquired owner unable to publish a higher epoch.
- The in-memory `CompareAndTransitionWithFencingEpoch` accepted any epoch greater than the persisted value. A caller could therefore skip the durable lease-publication step and transition state using an unpublished future epoch.

The WAL transition path already required exact equality, so the implementations did not share one contract.

## Changes

- `AdvanceFencingEpoch` now rejects only epochs lower than the persisted high-water mark.
- Re-publishing the current epoch is idempotent.
- A higher epoch is persisted before it can be used for recovery transitions.
- In-memory `CompareAndTransitionWithFencingEpoch` now requires exact equality with the published epoch, matching the WAL implementation.
- The cross-implementation conformance test now checks successful publication, idempotent same-epoch publication, stale publication rejection, stale transition rejection, and rejection of an unpublished future epoch.

## Safety invariant

For an operation with persisted recovery epoch E, a fenced state transition is accepted only when the caller presents exactly E. Epochs lower than E are stale; epochs greater than E are not accepted until explicitly published through `AdvanceFencingEpoch`.

## Validation

- Source changes and conformance assertions were reviewed through GitHub.
- Go formatting and test execution have not been run in this environment.
- The existing Go 1.23 Actions history has included runner-allocation failures with no executed steps/logs. This change must not be described as test-passing until an allocated runner executes the focused conformance test and the full supported suites.
