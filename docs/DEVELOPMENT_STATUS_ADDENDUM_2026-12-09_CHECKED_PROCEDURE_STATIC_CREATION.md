# Development addendum — checked Procedure Static Environment creation

Date: 2026-12-09

## Finding

Procedure activation frames now attach to their actual Static Environment, but the Static Environment factory still used the legacy `NewChildEnvironment` constructor. That constructor intentionally converts parent-registration failures into an already-closed sentinel Environment to preserve its old pointer-only API. Publishing that sentinel in a Module, Class Instance, or EvaluationContext Static registry would defer the real error and could leave a misleading registry entry.

## Change

- Changed `procedureStaticEnvironment` to return `(*Environment, error)`.
- All new Procedure Static scopes are now created through `NewChildEnvironmentChecked`.
- Module and Class Instance Static registries are initialized and populated only after successful parent registration.
- Existing cached Static scopes are reused as-is; the activation's `attachToParent` step remains the final guard against a scope whose owner has since begun teardown.
- Context-level Procedure Static storage follows the same checked construction contract.
- The nil-procedure fallback also uses the checked constructor.

## Regression coverage

Added `TestProcedureStaticEnvironmentRejectsExpiredOwnersWithoutPublishing` for both Module and EvaluationContext owners. It verifies that a closed parent yields `ErrEnvironmentParentClosed`, no Environment is returned, and no Static registry entry is published.

## Validation status

The implementation and regression test are committed. No local Go execution was available. CI must be inspected for the exact test commit; until a successful Go 1.23 run is available, this change is not considered test-verified.

## Next audit

Review Class Instance Static creation under concurrent disposal and validate that a failed checked creation cannot race a class instance's Static registry teardown. Then review cached Static Environment validation and the ownership of any legacy sentinel Environments.

## CI observation

The test commit `1824c72bbab7bce5abaa0b61caed1c3227aa5104` produced Go workflow run `48251432868` (run 18599). Both Go 1.23 jobs reported failure. The Jobs API again returned `steps: null` and no log URLs, so no failure cause can be established from the available evidence. The regression remains unverified pending actionable logs or a local Go 1.23 run.
