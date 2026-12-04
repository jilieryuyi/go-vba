# 2026-12-04 — Host Property Setter explicit Missing index

## Change

Host-facing `SetMemberWithArguments` represents omitted optional indexed-property arguments with `runtime.Missing()`. The setter previously treated every supplied index as a concrete value, unlike the general host procedure binder.

The setter now treats Missing as an omitted slot. Optional parameters are passed through `bindOptionalClassProcedureArgument`, preserving both declared defaults and Missing Variant behavior. A Missing value for a required index is rejected as Argument Not Optional.

## Regression coverage

Extended `TestClassPropertySetOptionalIndexDefaultIsApplied` to invoke the same Property Set through the host API with an explicit Missing index and verify that the declaration default is applied.

## Commits

- Implementation: `ba14cb4ec44ad321cbe3653ad4cb163e8ef65a5b`
- Test: `06ff46e75a1b71567a6de8ed48a530cd24d68a4d`

## Validation

The change is committed to `main`. CI status is checked separately; no test pass is claimed without a successful Go test run.
