# Session handoff — Class_Terminate spawn followed by error (2026-12-08)

## Change

Regression commit: `9f26440a796e95a618abc9a12d5d35418cf0357d`.

Added `TestEvaluationContextCloseRetainsInstanceCreatedBeforeClassTerminateError` to `internal/interpreter/context_class_terminate_new_instance_test.go`.

The spawner's `Class_Terminate` constructs a child object and then returns an injected error. The test asserts that the first Close preserves the original error, leaves the context retryable, and retains both the failing original instance and the newly registered child. The child's terminator must not run during the original detached teardown snapshot. A second Close must finish both instances without invoking the original spawn callback again or repeating the child's successful termination.

The test intentionally checks both registry entries: a failed lifecycle callback may leave its original instance registered as well as any instances it created. This distinguishes callback failure retention from the late-instance-only case.

## Validation

No local Go test, gofmt, race, vet, or Windows native Automation execution was performed. Check CI for the exact regression commit and require allocated runners with executed steps before reporting a pass.

## Next

- Add panic-after-spawn coverage with the same ownership assertions.
- Inspect whether a failed terminator can leave partially mutated Static locals and test retry semantics.
- Continue auditing instance disposal so successful field/Static releases are not repeated when a later cleanup phase fails.

## Architecture boundary

This is host-neutral VBA runtime lifecycle behavior. Office object-model integration remains an adapter to the user's existing Go Office kernel.
