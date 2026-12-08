# 2026-12-08 — Named/reordered duplicate ByRef Property Set regression

## Change

Added `TestPropertySetNestedNamedReorderedDuplicateByRefAliasesResumeNext` to `internal/interpreter/property_let_set_resume_next_byref_integration_test.go`.

The caller passes the same variable to both indexed ByRef parameters in reverse named order. The Property Set body forwards both aliases to a standard procedure, also in reverse named order. The inner procedure mutates both and raises error 786; caller Resume Next captures the error and continues.

Expected final value 116 verifies that repeated name-based reordering preserves shared storage identity. The test checks Err metadata, procedure-frame restoration, and handler-state cleanup.

## Argument binder review

Reviewed `argument_binding_plan.go`, `argument_binding_preflight.go`, `argument_binding_slots.go`, and `argument_binding_execute.go`. The planner maps named/positional arguments to formal positions before expression evaluation; execution recomputes and checks the plan before binding. This review did not identify a concrete implementation defect, so no runtime code was changed based on speculation.

## Validation

No local Go execution was performed. Actions run #15982 for the current docs-updated HEAD failed with both jobs reporting runner_id 0 and zero steps. Attempting to rerun failed jobs returned GitHub API 404 (the connected GitHub integration does not have access to that Actions operation). No gofmt, compile, test, race, vet, or Windows Automation pass is claimed.

## Next

Prioritize obtaining a runner-backed execution path. If CI allocation remains unavailable, arrange a local Go environment/runner rather than extending the suite indefinitely without execution.
