# ParamArray fixed-argument bridge audit — 2026-12-20

## Scope

Continue the MS-VBAL argument-list audit after correcting comma-placeholder semantics for ParamArray. The implementation uses two internal argument-position sentinels: `-1` for a supplied ParamArray element and `-2` for an omitted element that must be skipped.

## Progress

- [x] Audited the shared planner in `internal/interpreter/argument_binding_plan.go`: omitted positional inputs after the fixed-parameter boundary receive the dedicated skip sentinel; named arguments remain rejected for every procedure that declares ParamArray.
- [x] Audited source binding in `internal/interpreter/argument_binding_execute.go`: the omitted sentinel is skipped without evaluating the expression or appending an array element.
- [x] Audited Host preflight/staging in `internal/interpreter/host_procedure.go`: both negative positions avoid ByRef staging and reference callbacks; omitted ParamArray positions are forwarded as Missing markers to the Project invocation bridge.
- [x] Audited required-parameter preflight in `internal/interpreter/argument_binding_preflight.go`: both ParamArray sentinels are treated as variadic positions, while the ParamArray declaration itself is marked assigned.
- [x] Added `TestParamArrayOmittedElementsAfterFixedArgumentAcrossInvocationBridges` to the existing `internal/interpreter/procedure_paramarray_evaluation_order_test.go`. It exercises source, Project, and Host invocation with one required fixed argument followed by an omitted ParamArray element and one supplied element.
- [ ] Execute focused interpreter tests and `go test ./...`; GitHub Actions run #26403 is queued, not yet evidence of execution or success.
- [ ] Inspect Linux and Windows job steps/logs once runners are allocated; repair any actionable failure before marking validation complete.
- [ ] Continue clause-by-clause parity audit of default-member argument acceptance against the shared argument planner (MS-VBAL §§5.6.2–5.6.3), especially omission, ParamArray, and malformed signatures.

## Status

Implementation-path audit and consolidated regression are committed. Runtime validation remains pending. No overall MS-VBAL coverage percentage is claimed; 100% remains the target. Keep future interpreter ParamArray regressions in the existing module test file.
