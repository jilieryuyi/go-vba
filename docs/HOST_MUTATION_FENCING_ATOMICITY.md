# Host-side fencing atomicity contract

Date: 2026-12-10

## Why this contract is required

The delayed-worker takeover test covers a stale observation that returns after a successor has taken ownership. The current test adapter validates the active recovery token and epoch immediately before calling `ApplyMutation`.

That ordering still leaves a time-of-check/time-of-use window if lease validation and the Host mutation are separate operations:

1. Epoch 1 validates its lease.
2. The supervisor invalidates epoch 1 and epoch 2 takes ownership.
3. Epoch 1 continues and applies its previously authorized mutation.

A check immediately before a mutation is not, by itself, an atomic fence. A delayed goroutine or process can be descheduled between the check and the write.

## Required Host adapter semantics

The Host mutation boundary must provide one indivisible operation with all of these conditions:

- Verify the operation identity and immutable mutation fingerprint.
- Verify the supplied fencing epoch is not older than the highest epoch already accepted for that operation/domain.
- Verify the ownership token is the currently accepted token for that epoch, or use an equivalent Host-owned capability.
- Compare the current Host value with the expected state.
- Apply the mutation only when the comparison succeeds.
- Advance/persist the accepted fencing epoch as part of the same atomic commit as the Host mutation decision.

The Host must reject stale epochs even if the caller passed a lease check earlier. The fencing authority must be enforced by the resource being mutated (or by a transaction coordinator that atomically commits both the fence and the mutation). A separate file lease check followed by an unrelated Host write is insufficient.

## Required outcomes

| Situation | Required result |
|---|---|
| Current epoch, expected state matches | Apply once and persist the accepted epoch |
| Current epoch, expected state differs | Persist/return Conflict; do not overwrite |
| Older epoch after takeover | Reject as stale; do not mutate |
| Same epoch and same operation retried | Return the prior idempotent outcome |
| Same epoch with a different fingerprint | Reject as identity/fingerprint conflict |
| Host commit succeeds but response is lost | Retry observes the committed receipt/state; never apply twice |
| Fence update succeeds but Host mutation fails | Must not leave a partially committed fence/mutation pair |

## Test matrix to add

1. Pause epoch 1 after it has passed any preliminary lease check but before the Host's atomic mutation boundary.
2. Invalidate epoch 1 and acquire epoch 2.
3. Let epoch 2 commit a mutation or a Conflict outcome.
4. Resume epoch 1.
5. Assert that epoch 1 cannot mutate Host state or replace epoch 2's durable receipt.
6. Repeat with the pause placed inside the Host's atomic transaction boundary; verify the successor cannot interleave until the transaction commits or aborts.
7. Run the test against the real persistent Host adapter, not only an in-memory adapter.
8. Run under `go test -race ./...` and across separate processes sharing the same persistence backend.

## Scope boundary

This contract applies to Host interop and durable recovery. It does not move Office document parsing, layout, or rendering into GoVBA. The existing Go Office kernel remains the Office-processing core; GoVBA remains the VBA language runtime and reaches the kernel through a Host Adapter.

## Validation status

This document records a required correctness boundary, not a claim that the current adapter already provides atomic cross-resource fencing. The latest recorded Actions run for commit `7960ba0dc2b2906e1b3149e25c2247bf23064d7a` completed with failure, and GitHub returned no job steps or downloadable logs for the run. No passing test result is claimed here.


## Reusable GoVBA atomic Host adapter contract

The runtime now exposes `HostArgumentTransactionAtomicMutationStore` and `HostArgumentTransactionAtomicMutationAdapter` in `host_argument_transaction_mutation_fencing.go`.

The adapter derives the stable `HostArgumentTransactionMutationIdempotencyKey` from the operation identity and mutation sequence, validates the lease token/epoch pair, and calls `ApplyMutationAtomically`. The store is the resource-owner boundary and must commit, as one durable transaction:

1. Current ownership-token validation.
2. Monotonic durable fencing-epoch validation/update.
3. Idempotency-key lookup/recording and prior-outcome return.
4. Expected-before/expected-after comparison.
5. Host side effect or durable conflict outcome.

The adapter does not pretend to provide atomicity itself. A concrete Office Host implementation must map this contract to its own transaction/serialization primitive. The in-memory test implementation only validates the API contract and cannot prove cross-process durability.

New regression coverage:
- Stable key generation and exactly-once effect across a successor lease retry.
- Stale epoch rejection before idempotency replay.
- Invalid fence and mutation rejection before reaching the Host store.
- End-to-end use by the lease-backed batch recovery coordinator.

Validation remains pending until a runner executes the Go suite and Windows Automation jobs.
