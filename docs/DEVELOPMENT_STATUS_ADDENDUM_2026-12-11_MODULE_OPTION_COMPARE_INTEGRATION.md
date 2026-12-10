# Development status addendum — module-scoped Option Compare integration

Date: 2026-12-11

## Change

Added interpreter integration coverage proving that module-level `Option Compare` remains attached to the module that declares a procedure:

- A Text-comparison module performs case-insensitive Like and equality operations.
- A Binary-comparison module performs case-sensitive Like operations.
- A Binary module calls into the Text module; the callee uses its own Text mode.
- Returning from the cross-module call restores the caller's Binary mode.
- Repeated calls verify that Text mode does not leak into later invocations.
- `ExecuteModule` executes statements using the target module's own comparison mode.

This covers the full path from parsed module option metadata, through `RegisterModule` and procedure activation, to expression evaluation. The existing implementation already switches `c.Options` to the callee module's immutable options for the activation and restores the caller's options on return; these tests pin that behavior.

## Commit

- `82b4fb1f0c354d2c0a526199143a23413e59976d` — integration tests.

## Validation

The Actions run for this commit (`48635333241`) reports failure for both jobs, but each job has `steps=null`; the runner did not expose test execution. No local Go test result is claimed.
