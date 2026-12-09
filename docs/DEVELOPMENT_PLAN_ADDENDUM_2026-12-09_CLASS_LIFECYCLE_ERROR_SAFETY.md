# Development addendum — Class lifecycle error safety

Date: 2026-12-09

## Problem

Class disposal aggregates errors from event detachment, temporary argument cleanup, Static Environment closure, field Environment closure, and the one-shot Class_Terminate callback. Those errors can originate in Host adapters or user-provided cleanup implementations.

Wrapping such an error with `fmt.Errorf("%w")` or placing it in `errors.Join` does not make its formatter safe. A caller formatting the final aggregate could still invoke a hostile leaf `Error()` method and panic outside the original callback boundary.

## Change

Added `classLifecycleError` and `preserveClassLifecycleError`. The wrapper computes and caches a safe diagnostic before returning from the Class lifecycle boundary, and implements `Unwrap` to preserve the original error chain.

- `finishDisposeUnderGuard` now returns a safely preserved cleanup aggregate.
- `dispose` safely preserves the Class_Terminate error before adding lifecycle context.
- `errors.Is` and `errors.As` continue to traverse the original Host error chain.

The wrapper is applied at the Class lifecycle boundary rather than changing generic Environment or Context error semantics.

## Regression coverage

Added `TestPreserveClassLifecycleErrorCachesSafeMessageAndPreservesCause`, covering a joined cleanup aggregate containing an error whose formatter panics. It verifies stable repeated formatting and preservation of both `errors.Is` and `errors.As`. Added a nil-input contract test.

## Validation

Changes are committed to `main` and the relevant source/test files were fetched back for verification. No local Go test execution is claimed. GitHub Actions has recently reported failures with missing job-step and log metadata, so CI root cause remains undiagnosed.
