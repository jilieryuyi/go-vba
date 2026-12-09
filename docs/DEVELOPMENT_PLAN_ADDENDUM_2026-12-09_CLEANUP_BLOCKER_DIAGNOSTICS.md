# Development addendum — cleanup blocker diagnostics

Date: 2026-12-09

## Implementation

Added an internal `cleanupPhaseBlocker` diagnostic record and `cleanupPhaseBlockers` query to the EvaluationContext lifecycle implementation.

The query reports:
- Outstanding registry obligations by their actual owner name and count.
- Legacy/retry queue obligations under stable queue labels such as `queue:variant` and `queue:persistent-lvalue`.
- Transitive blockers inherited from all earlier cleanup phases.
- Unknown phase values as a fail-closed diagnostic (`phase:unknown`).

`cleanupPhaseBlocked` now delegates to the diagnostic query, so the boolean gate and its explanation share one source of truth.

## Tests

Added `TestEvaluationContextCleanupPhaseBlockersExplainTransitiveDependencies`, covering:
- A Variant token blocking Environment teardown transitively.
- Completion removing that blocker.
- A legacy persistent-LValue queue entry being reported with its queue label.

The existing phase-order test continues to verify owner-to-phase gating.

## Validation

Changes are committed to main. CI status should be checked on the associated workflow run; no local Go test execution is represented by these commits.

## Follow-up

Expose a read-only public snapshot only if an external host integration needs it. Keep the internal diagnostic representation independent of Office adapter APIs.
