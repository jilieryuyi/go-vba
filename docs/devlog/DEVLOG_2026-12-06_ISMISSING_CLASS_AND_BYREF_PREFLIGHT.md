# IsMissing class coverage and ByRef preflight regression

## Changes

- Added a class-instance method regression for `IsMissing`, covering an omitted Optional Variant and explicitly named Empty/Nothing values.
- Added a source-call regression that supplies a caller variable to a ByRef parameter and then makes the mapping invalid through duplicate or unknown named arguments.
- The ByRef regression asserts that the caller variable remains unchanged when argument planning rejects the call.

## Shared-path assessment

The current implementation routes source procedure calls through `planProcedureArgumentPositions` before `bindPlannedProcedureArguments`. The planner checks named/positional ordering, unknown names, duplicates, Optional Variant omission constraints, ParamArray placement, and required parameters before the execution binder evaluates argument expressions or resolves ByRef cells. The new regression protects this ordering at the public interpreter call boundary.

Class method calls share the same planned argument binder; the class test separately verifies that the Missing sentinel survives instance dispatch.

## Verification

Changes are committed to `main`. No local Go test execution or successful CI run is confirmed in this session. Do not treat these regressions as passing until a runner reports actual Go test output.

## Next

- Extend invalid-mapping/ByRef preservation coverage to Property Get/Let/Set and Automation dispatch.
- Exercise mapping failures after class receiver resolution and ensure receiver/module context is restored.
- Execute focused tests, `go test ./...`, `go test -race ./...`, and `go vet ./...` on a functioning Go 1.23 runner.
