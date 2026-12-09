# Class lifecycle panic cause handling

Date: 2026-12-09

## Finding

The Class_Initialize and Class_Terminate panic boundaries converted panics into readable errors, but used plain formatted errors. When user VBA or a Host callback panicked with an error value, the lifecycle boundary did not itself expose that cause through errors.Is/errors.As.

## Change

- Added private `classLifecyclePanicError`, recording the lifecycle callback name and original panic value.
- Added `Unwrap() error` for error-valued panic payloads.
- Switched both `invokeClassInitialize` and `invokeClassTerminate` to this typed error.
- Kept panic formatting protected by `safeLifecyclePanicMessage`.
- Did not alter Class_Terminate one-shot semantics or retryable instance resource cleanup.

Added direct regression tests for both lifecycle boundaries.

## Commits

- Runtime: `188bf422edbdabcd8df2e0779b7ba771e9c27568`
- Tests: `add71f8a96096b813eb8fbef086ef79d30c8b1a5`

## Validation

Go formatting and tests were not executed in this session. Focused tests, race detector, full suite, and vet remain pending.
