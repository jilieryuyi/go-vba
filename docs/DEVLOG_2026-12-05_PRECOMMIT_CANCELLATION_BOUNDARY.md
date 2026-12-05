# 2026-12-05 — Cancellation after final Stage, before Commit

## Change

- `hostArgumentTransactionScope.commit` now checks the invocation context before marking Commit as attempted.
- If cancellation is already observable after the final successful Stage, Commit is not called. The scope remains Active, allowing its normal finish path to Rollback with a cancellation-detached context and then Close.
- Added the external-package regression `TestExternalHostAdapterSessionCancellationAfterSuccessfulStageBeforeCommitRollsBack`. Its Stage wrapper first delegates successfully, then cancels the invocation context while returning nil. It verifies `errors.Is(err, context.Canceled)`, zero Commit attempts, unchanged Host value/version, and exactly one Begin/Rollback/Close.

## Boundary contract

Cancellation observed before Commit begins is rollback-safe. Once the adapter's Commit callback has been invoked, the outcome may be unknown; the runtime must not issue Rollback or retry Commit automatically. This preserves the existing Commit-attempted terminal-state rule.

## Validation

- Runtime change: `dddaf880f380a57a8fac81786af14808257363b2`.
- External conformance test: `3023148feb23220c23ff239b44c7d1232b84f7a2`.
- CI pending; no local Go test execution is claimed.
