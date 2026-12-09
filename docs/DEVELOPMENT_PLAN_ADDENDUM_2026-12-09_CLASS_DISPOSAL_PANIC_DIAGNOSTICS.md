# Development addendum — class disposal panic diagnostics

Date: 2026-12-09

## Change

Expanded direct `EvaluationContext.ReleaseObject` regression coverage for cleanup panics:

- An error-valued panic payload remains discoverable through `errors.Is` after the disposal boundary converts the panic to `InterpreterCallbackPanicError`.
- A panic payload whose `Error()` method panics cannot make formatting the returned disposal error panic again; the diagnostic falls back to a stable formatter-failure message.
- Both failed cleanup paths leave the class instance registered and retryable. A later successful cleanup completes disposal.

The tests exercise explicit disposal rather than relying on the outer `EvaluationContext.Close` recovery path.

## Validation

- Commits: `1e5fddf744ed9c8935c76fa9015bd582092ba62c`, `81042b75d6b47e5e03fd8381cd8c2b5fbef40338`.
- The workflow for the first test commit failed before runner allocation (`runner_id=0`, no steps).
- The workflow for the second commit was queued when this note was written. No test, race, vet, or Windows Automation pass is claimed until job steps actually execute.

## Next

Continue with disposal retry tests across multiple owned resources, including mixed successful cleanup, error return, and panic in a single teardown pass. Preserve the one-shot `Class_Terminate` rule and keep retryable resource ownership attached until each release succeeds.
