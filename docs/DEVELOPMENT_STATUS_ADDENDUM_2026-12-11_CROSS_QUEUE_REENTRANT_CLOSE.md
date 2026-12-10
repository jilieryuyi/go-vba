# Cross-queue handoff under reentrant Close

Date: 2026-12-11

Added `TestContextCloseReentrantCrossQueueHandoffRespectsPhaseOrder`.

Two lifecycle directions are covered:

- Enumerator -> Host Lease: a callback attempts nested Close and registers a Host Lease. Since Host Lease cleanup is a later phase, the same outer Close must drain it.
- Host Lease -> Enumerator: a callback attempts nested Close and registers an Enumerator after its phase has passed. The current Close must stop with `ErrHostCleanupPending`; a later Close drains the transferred obligation.

Both tests assert nested Close returns `ErrEvaluationContextCloseReentrant`, callback counts are exact, cleanup validation succeeds at stable boundaries, and teardown eventually completes.

Commit: `37c6b92e28a1a9387dbc95a5215154105190baa5`.

Production behavior unchanged. No local Go test/race/vet/gofmt result is available. CI results must include executed steps/logs to count as verification.
