# Recovery lease panic cause preservation

Date: 2026-12-09

## Finding and change

The recovery lease acquisition and release wrappers converted adapter panics into formatted errors, but an error-valued panic payload was not exposed through `errors.Is` / `errors.As`. This discarded useful adapter diagnostics even though the panic was safely contained.

Added private `hostByRefRecoveryLeasePanicError` with callback stage and original panic payload. Its `Unwrap` preserves an error-valued panic cause. Both acquisition and release wrappers now return this typed error while retaining the existing cleanup semantics: acquisition panic transfers no release callback, so the adapter remains responsible for cleaning resources not transferred before panicking.

Added direct regression tests for both callback stages.

## Commits

- Runtime fix: `996d2f671efa47fb5a23caeee13cab3b139629de`
- Tests: `3c65ed47de3f748e600039f8111c96203ca5591a`

## Validation

No Go test execution is confirmed in this session. Run gofmt, the focused tests, race detection, the full suite, and vet.
