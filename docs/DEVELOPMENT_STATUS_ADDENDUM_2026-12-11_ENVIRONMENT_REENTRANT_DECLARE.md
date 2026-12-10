# Reject declarations from Environment Release callbacks

Date: 2026-12-11

## Regression added

Added `TestEnvironmentCloseRejectsDeclarationFromReleaseCallback` in `internal/interpreter/environment_close_rejects_reentrant_declare_test.go`.

The test gives an Environment an owned object whose Release callback attempts to declare a new variable in the same Environment while teardown is active.

Assertions cover:
- the callback is invoked exactly once;
- the reentrant Declare is rejected with `ErrEnvironmentClosed`;
- no late variable is inserted into the Environment's storage map;
- the original Close completes successfully.

This covers the teardown side of the admission boundary. The preceding declaration-clone regression verifies that Close cannot pass an operation already admitted before teardown; this regression verifies that a new declaration cannot enter after Close has published the closed state and released the lifecycle lock to run Host cleanup callbacks.

## Commit

- `cd16a5dc4ed04f363f8fee875f78f0165d89ab76` — reentrant declaration rejection regression.

## Validation

Not run locally. A retry of the preceding GitHub Actions failed jobs was requested separately; results must be checked before claiming CI success.
