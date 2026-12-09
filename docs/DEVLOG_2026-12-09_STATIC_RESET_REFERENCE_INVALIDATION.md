# Static reset and stale dispatch references — 2026-12-09

## Scope clarification

The module Static reset APIs do not reset or close the EvaluationContext. They close only the persistent procedure-Static Environment instances registered for the selected module(s). Module-level variables and unrelated procedure Static environments remain independent.

A context-wide proxy revision generation bump would therefore be too broad: it could invalidate unrelated live Host proxies even though their owning storage was not reset.

## Existing lifecycle contract confirmed

Each Environment dispatch reference is bound to the exact Environment storage owner. Environment.Close prevents subsequent reference reads and writes. Static reset calls closeTrackedEnvironment and removes registry aliases only after successful Environment cleanup. If cleanup fails, the Environment and its aliases remain registered for retry.

## Regression test added

TestResetModuleStaticLocalsInvalidatesPreviouslyIssuedDispatchReferences verifies that:
- a dispatch reference obtained from a procedure-Static Environment works only while that Environment is live;
- successful ResetModuleStaticLocals invalidates the old reference for both reads and writes;
- creating replacement Static storage does not revive the old reference or redirect it to the new Environment;
- the replacement Environment remains independently writable.

This confirms the correct invalidation boundary is the Environment storage owner, not the whole EvaluationContext. No context-wide generation counter is introduced because it would violate the narrower reset semantics.

## Commits

- 7a09fdba3d5aed02bf498e4520da8182df06885d — regression test for stale dispatch references after Static reset.
- d8e551941f6725cdaa32d08629f379097c2d40ed — comment formatting cleanup.

## Verification

The test is committed but not locally executed. The available GitHub Actions runs continue to fail before runner assignment: jobs report runner_id=0, empty steps, and complete within seconds. Their logs are unavailable (BlobNotFound). This is not a successful test result and does not establish a code failure either.

## Next

Continue auditing stale dispatch references and Host proxy callback paths. Keep Static reset scoped to the Environment being discarded; do not add an EvaluationContext-wide generation invalidation unless a reset operation actually resets the entire context.
