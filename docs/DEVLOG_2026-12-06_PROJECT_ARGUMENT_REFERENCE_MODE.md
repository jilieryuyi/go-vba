# Project procedure argument reference-mode contract — 2026-12-06

## Change

`EvaluationContext.InvokePublicProcedure` now validates `ProjectProcedureArgument.Reference` immediately after argument-position planning and before reading caller variables or evaluating Optional defaults.

A `VariableReference` is a storage alias and is accepted only for a supplied, non-Missing `ByRef` parameter. The bridge rejects references attached to:

- `ByVal` parameters, which consume the supplied `Value` snapshot;
- ParamArray elements, which are value elements;
- omitted Optional arguments, which have no caller storage.

Previously the project bridge read a supplied `VariableReference` even for `ByVal`, and ParamArray elements could also be sourced through references. That behavior contradicted the public argument contract and made passing mode depend on an incidental reference field.

## Regression coverage

`TestInvokePublicProcedureRejectsReferencesOutsideNonMissingByRef` covers ByVal, omitted Optional, and ParamArray reference misuse, and confirms the caller variable remains unchanged after rejection. Existing cross-context ByRef tests continue to cover the supported alias path.

## Verification

Changes committed to `main`. CI status is checked separately; a workflow failure before runner allocation is not treated as a test result.
