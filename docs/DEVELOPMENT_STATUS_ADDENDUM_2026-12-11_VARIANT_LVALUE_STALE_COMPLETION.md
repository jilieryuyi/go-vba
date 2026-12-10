# Stale completion handling in Variant and LValue cleanup queues

Date: 2026-12-11

## Production changes

The Context.Close drains now treat completed dependency tokens as stale queue records in three additional phases:

- Clone rollback: discard the stale entry and clear its `cloneCleanupRetained` deduplication marker.
- Temporary Variant: do not release an already-discharged object-reference graph again.
- Persistent LValue: do not release an already-discharged snapshot graph again.

This extends the earlier Host Lease, Enumerator, and Host Transaction handling.

## Regression coverage

Added `TestTrackedVariantQueuesDiscardExternallyCompletedTokens` for temporary Variant and persistent LValue. A secondary borrower/proxy owner releases the object and completes the token before Context.Close. The test requires one release total, empty queue, zero pending tokens, and successful cleanup validation.

## Commits

- `d0120b4bd897f01e0da50020ccf673356c9ff97f` — stale queue handling for Clone, Variant, and LValue.
- `1488096649a206f74d6eb57e1a75c72019b08551` — regression tests.

No local Go test/race/vet/gofmt run is available. CI must be judged from executed steps and logs, not job conclusions alone.
