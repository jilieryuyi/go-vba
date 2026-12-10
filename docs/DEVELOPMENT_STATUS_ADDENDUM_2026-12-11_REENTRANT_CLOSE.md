# Reentrant Context.Close callback ownership regression

Date: 2026-12-11

Added `TestContextCloseCallbackReentryDoesNotStealRetryOwnership`.

The test queues a Host transaction cleanup callback. On its first invocation, the callback calls `EvaluationContext.Close` recursively and then returns an injected failure. Assertions cover:

- The nested Close is rejected with `ErrEvaluationContextCloseReentrant`.
- The outer Close returns the original cleanup failure.
- The cleanup callback is invoked only once in the failed pass.
- The transaction token remains pending and attached to its queue.
- `ValidateCleanup` accepts the quiescent retry state.
- A later Close retries the callback once, completes the token, and closes the context.

Commit: `1c76c2715cd1a9b71dd716696e9a03d0dbc293af`.

This is regression coverage for the existing `closeActive` guard; production behavior is unchanged. No local Go test/race/vet/gofmt pass is claimed.

Next: expand callback-driven admission coverage across cleanup queues and audit cross-owner completion/transfer races.
