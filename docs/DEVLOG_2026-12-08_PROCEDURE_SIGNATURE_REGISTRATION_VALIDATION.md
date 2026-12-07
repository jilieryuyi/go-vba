# 2026-12-08 — Validate callable signatures before publishing modules

## Change

Moved declaration-level procedure parameter validation into `validateModuleProcedureTypes`, which is already run while standard modules and class modules are staged for registration.

Ordinary Sub, Function, and Property Get declarations now validate their parameter lists before publication. This rejects unsupported ByVal arrays, invalid passing modes, duplicate parameter names (case-insensitive), malformed Optional ordering, and invalid ParamArray declarations at registration time rather than waiting for a call to reach the invocation boundary.

Property Let/Set are deliberately excluded from the ordinary validator because their final assigned-value parameter follows optional index parameters; those declarations continue through the dedicated property setter/accessor contract validation.

## Regression coverage

- Existing standard-module registration test for ByVal arrays now exercises the early validation path.
- Added class-registration cases for ByVal arrays, duplicate parameter names, and a required parameter following an Optional parameter.
- Each class regression asserts that rejected declarations do not publish the class in the registry.

## Verification

Changes are committed. GitHub Actions currently reports jobs failing before runner allocation (runner_id=0 and no steps); no compile/test success is claimed. Run focused interpreter tests and the complete Go/Windows Automation matrix when an execution runner is available.
