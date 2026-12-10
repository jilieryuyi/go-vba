# Host fencing barrier and delayed mutation race regression

Date: 2026-12-10

## Change

Added `TestAtomicFencedHostLedgerBarrierSerializesWithConcurrentDelayedMutation`.

The test runs 64 independent races between:
- a former owner attempting a mutation at fencing epoch 1; and
- a successor publishing fencing epoch 2 through the bridge.

Both operations enter the same test Host ledger commit boundary. The former owner's operation may linearize before the successor barrier; that outcome is valid because it committed before ownership handoff reached the Host. If the barrier linearizes first, the old request must be rejected.

After both concurrent calls complete, the test always retries the old epoch and requires `ErrHostArgumentTransactionMutationStaleFencingEpoch`. It also checks that the Host high-water remains at epoch 2 and that the race never produces more than one business effect.

## Invariant

The meaningful guarantee is not that a request already inside the Host transaction can be retroactively cancelled. It is that once `AdvanceFencingEpoch(2)` returns, no later epoch-1 mutation can commit. The Host adapter must serialize the barrier and mutation against the same durable fence record or equivalent atomic primitive.

## Validation boundary

This is a concurrency regression against the in-memory mutex-backed conformance fixture. It does not prove a database's cross-process serialization, crash durability, or Office/COM behavior. The test has been committed but has not been executed in this environment; Go 1.23 tests, race, vet, gofmt, and Windows Automation remain unverified.
