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


## Deterministic in-flight request regression

Added `TestAtomicFencedHostLedgerRejectsMutationDelayedBeforeHostCommitBoundary`.
Unlike the scheduler race above, this test controls the ordering explicitly:
1. epoch-1 mutation enters the adapter bridge and pauses before the Host commit boundary;
2. epoch-2 fencing barrier commits and returns;
3. the delayed epoch-1 request is released into the Host transaction;
4. the Host rejects it as stale, with no state change, effect, or idempotency receipt.

This proves the contract's critical ordering in the executable fixture without relying on scheduler luck. It remains a fixture-level test; a production Host adapter must provide the same serialization using its durable transaction/locking primitive.


## Idempotency semantic-alias regression

Added `TestAtomicFencedHostLedgerRejectsIdempotencyKeyReuseAcrossMutationSemantics`.
The stable key intentionally identifies an operation sequence rather than embedding mutable payload bytes. Therefore the Host receipt must additionally compare a canonical digest of the complete mutation semantics. The regression changes the target identity and ExpectedBefore independently while retaining the same operation/sequence key; both reuses must be rejected without advancing the fence, changing state, or adding another effect/receipt.


## Ambiguous commit-response cancellation regression

Added `TestAtomicFencedHostLedgerReplaysAfterCommitResponseCancellation`.
The adapter commits the state change and durable receipt, then cancels the caller context before returning. The bridge must report cancellation (the caller did not observe a definitive success); a retry with a fresh context and the exact same idempotency key must resolve the outcome from the Host receipt and must not repeat the effect. This models the important commit-success/response-lost window. As with the other fixture tests, it verifies protocol behavior, not actual storage crash durability.
