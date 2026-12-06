# Preserve cancellation and unknown Commit outcome together

Date: 2026-12-07

## Change

Added `TestHostProcedurePreservesCanceledAndUnknownCommitOutcomeTogether`.

The adapter error deliberately joins two distinct facts:

- `context.Canceled`: the transport/invocation operation was canceled.
- `ErrHostArgumentCommitOutcomeUnknown`: publication may already have occurred.

The regression asserts that both causes remain discoverable through `errors.Is`, while the public transaction outcome is classified as `CommitOutcomeUnknown`. It also verifies that Commit remains terminal, Rollback is never attempted, and Close is called exactly once.

This prevents callers from mistaking a canceled transport for proof that no Host write occurred. Retrying such an operation blindly could duplicate side effects.

## Verification

Test commit: `b6b3bee7e72fc535c7294058fc5762fc84f20f3b`.

Runner-backed execution is pending; no test pass is claimed.
