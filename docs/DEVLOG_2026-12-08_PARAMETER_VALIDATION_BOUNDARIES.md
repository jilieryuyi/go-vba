# 2026-12-08 — Complete parameter validation at setter boundaries

## Implementation

- Procedure parameter names are now required to be non-empty after trimming whitespace. Duplicate names remain case-insensitive.
- Property Let/Set assigned-value parameters now pass through the shared single-parameter validator, in addition to setter-specific checks.
- This closes a validation gap where the final assigned-value parameter bypassed the ordinary ByVal-array restriction and could carry a default expression despite being required.

## Regression coverage

- Empty, whitespace-only, and tab-only parameter names.
- Property setter ByVal array assigned-value parameter.
- Property setter empty assigned-value name.
- Property setter default expression on a required assigned-value parameter.
- Existing valid ByRef arrays and final Variant ParamArray behavior remain covered.

## Verification

GitHub changes are committed. Actions have previously failed before runner allocation; this is not evidence of a Go test failure, but it also means the new changes have not been compiled or executed in CI. Focused tests and full platform matrix remain required.
