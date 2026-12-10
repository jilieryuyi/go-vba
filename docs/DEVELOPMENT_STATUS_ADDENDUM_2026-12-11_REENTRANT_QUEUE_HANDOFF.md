# Reentrant cleanup queue handoff coverage

Date: 2026-12-11

Added `TestContextCloseReentrantQueueHandoffRetainsNewObligation` to `context_close_reentrant_callback_test.go`.

The table-driven test covers the Enumerator and Host Lease queues. During the first cleanup callback, the callback recursively invokes `Context.Close` and then enqueues a fresh obligation into the same queue. Assertions require:

- Nested Close returns `ErrEvaluationContextCloseReentrant`.
- The outer Close returns `ErrHostCleanupPending`.
- Exactly one transferred queue entry remains after the first pass.
- `ValidateCleanup` succeeds at the retry boundary.
- A second Close runs the transferred callback exactly once, drains the queue, and completes context teardown.

Commit: `50e477c5e01db37737a92f7e822b138ae3df06bc`.

This is regression coverage only; production behavior is unchanged. No local Go test/race/vet/gofmt result is available. CI must be evaluated based on whether test steps actually ran, not only the job conclusion.

Next: cross-queue handoff under nested Close, followed by cross-owner obligation completion and token identity tests.
