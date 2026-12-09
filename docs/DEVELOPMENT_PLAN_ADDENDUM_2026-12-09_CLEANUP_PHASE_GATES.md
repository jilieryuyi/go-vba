# Development addendum — centralized cleanup phase gates

Date: 2026-12-09

## Implementation

The EvaluationContext teardown path now names its ordered cleanup boundaries with an internal `cleanupPhase` type:

1. Class termination prerequisites (Host leases, enumerators, rejected transactions).
2. Clone rollback.
3. Temporary Variant cleanup.
4. Procedure activation cleanup.
5. Persistent LValue snapshot cleanup.
6. Environment teardown.

`cleanupPhaseBlocked` centralizes the queue and token checks for these boundaries. Existing helper predicates delegate to it, and the Close path uses the phase gate at the class-termination, Variant, procedure-frame, persistent-LValue, and environment boundaries.

The gate is fail-closed for an unknown phase value. This keeps future phase additions from accidentally becoming runnable without an explicit prerequisite definition.

## Tests

Added `TestEvaluationContextCleanupPhaseGatesFollowDependencyOrder`. It verifies:
- An empty context does not block any known phase.
- Each cleanup owner blocks its own phase and every dependent later phase.
- Completing the owner's token immediately removes that dependency.
- Unknown phase values are blocked.

## Validation status

The commits are on main. GitHub Actions run `48244999995` failed before runner initialization: both jobs report runner ID 0 and no steps. No Go compile or test result is available from that run; do not interpret it as a code-test failure or a pass.

## Next

The next step is to make phase readiness observable as structured diagnostics and use the same dependency definition for Close's retry report, avoiding a second, separately maintained list of blocked owners.
