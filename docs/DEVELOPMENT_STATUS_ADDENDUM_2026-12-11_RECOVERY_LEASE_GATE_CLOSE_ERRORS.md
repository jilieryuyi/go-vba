# Recovery Lease gate-close error propagation — 2026-12-11

## Implementation

The file-backed Recovery Lease store now propagates gate-handle close failures from all three ownership-sensitive paths:

- `Acquire`: a gate close failure is returned, and a newly published lease marker is rolled back before returning a nil lease.
- `ValidateActiveRecoveryLease`: the close error is joined with any validation error instead of being silently discarded.
- `PublishReceiptWithActiveRecoveryLease`: the close error is joined with the publication result after the callback has run.

The validation/publication paths install the store's injectable close function on the acquired gate so failure behavior can be tested deterministically.

## Regression coverage

Added `TestRecoveryLeaseGateCloseErrorsPropagateFromValidationAndReceiptPublication`:

- Injects a one-shot close failure after validation and verifies `errors.Is` observes it.
- Verifies the next receipt publication succeeds and invokes its callback exactly once.
- Injects a close failure after a successful receipt callback and verifies the close error is returned without hiding the fact that the callback ran.
- Releases the lease after restoring normal close behavior.

The last case is intentionally important: a post-callback gate-close error means the callback may already have published its durable receipt. Callers must reconcile through the idempotent receipt/operation identity; they must not blindly replay a non-idempotent Host mutation merely because the wrapper returned an error.

## Commits

- `185e8f0d10a841b82251da7a7710fc2ec2d33726` — propagate close errors from validation and receipt publication.
- `fdef4c02b9857a8a825e07267fc5d13e86cec583` — add validation/publication close-failure regression.
- `67dfa707d55fd84a03aa9eff402ff66871a52363` — current documentation handoff commit at the time of this note.

## Validation

Actions Run #23121 (`48738013564`) reports both Go 1.23 jobs as failed, but the Jobs API exposes no runner assignment, no steps, and no logs; the log endpoint returns `BlobNotFound`. This is not evidence of a Go test failure and is not a passing test result. Formatting, compilation, unit tests, race tests, vet, and Windows-native tests remain unverified until a runner actually executes the workflow.

## Platform-audit correction

An earlier status paragraph overstated the Windows Recovery Lease pathname-fallback gap. The development plan's later audit correction records that Windows already has dedicated NT handle-relative implementations for gate, marker, epoch, and temporary-cleanup operations. The Windows pinned-directory primitive test proves only that primitive boundary; the remaining design question is whether the store/lease lifecycle should retain a native root-directory handle across rename/replacement, with explicit Close and retry semantics. Do not duplicate the existing NT-relative migration.

## Next work

1. Keep the CI runner-allocation blocker separate from source-level defects; do not weaken validation commands.
2. Continue the public `NativeAutomationEventSource.SubscribeAutomationEvent` fake-COM setup/rollback integration regression already tracked in `docs/DEVELOPMENT_PLAN.md`.
3. Before accepting the receipt-close path as fully safe, audit the epoch-guarded receipt wrapper and its caller's duplicate/reconciliation behavior; ensure a post-publication close error cannot cause a Host mutation to be replayed.
4. Run the focused Go tests, full `go test ./...`, race, vet, Linux checks, and Windows native suite on actual runners. Do not mark any as passed without execution evidence.
