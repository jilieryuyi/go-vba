# Development status addendum — single-module Static cleanup handoff

Date: 2026-12-09

## P10-17 follow-up — single-module reset path

The previous callback-handoff barrier covered bulk Static reset used by EvaluationContext.Close, but the public single-module ResetModuleStaticLocals path still continued across later procedures after a Static Release callback handed new cleanup work to the context.

Implemented in internal/interpreter/context.go:

- Refuse to begin a single-module Static reset while any context-owned cleanup obligation is already pending.
- Check for newly handed-off cleanup work before each procedure Static scope.
- After closing a Static Environment, stop the reset pass if its callback registered a Host lease, enumerator, transaction, clone, Variant, frame, or l-value cleanup obligation.
- On successful close, remove every alias of that shared Static Environment before stopping; on failed close, retain the environment and its aliases for retry.
- Return ErrHostCleanupPending so callers can distinguish the deferred reset from an ordinary successful reset.

Added internal/interpreter/module_static_cleanup_handoff_test.go. The test creates two ordered Static scopes. The first scope's Release callback registers a Host lease cleanup. The test verifies the later scope remains registered and untouched, drains the transferred callback, retries the single-module reset, and verifies the later scope closes exactly once.

## Validation status

Source and regression test are committed. GitHub connector operations in this session do not provide a Go execution environment. No gofmt, go test, race, vet, or Windows test pass is claimed. CI remains required.

## Next

- Add equivalent single-module reset coverage for a failed Release that also registers a cleanup obligation.
- Cover multiple aliases to the same Environment across modules under callback handoff.
- Expand callback matrix to enumerator, transaction, Variant, and frame queues.
- Review whether explicit cleanup dependency tokens can replace conservative barriers without changing ownership or retry behavior.

### Additional failure-path coverage

Extended internal/interpreter/module_static_cleanup_handoff_test.go with a second deterministic case: the first Static object's Release callback both registers a Host cleanup obligation and returns an injected release error. The test verifies that the failed Static environment and later unvisited Static environment both remain registered, then drains the handed-off callback and retries. Both Static scopes must close exactly once on the successful retry.
