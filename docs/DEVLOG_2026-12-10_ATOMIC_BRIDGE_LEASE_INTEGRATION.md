# Atomic bridge lease integration and ambiguous-commit recovery

Date: 2026-12-10

## Interface correction

The atomic Host bridge previously returned only `HostArgumentTransactionFencedMutationAdapter`, while the lease-backed batch coordinator constructor accepted `HostArgumentTransactionMutationAdapter` and then asserted the fenced interface. Because the fenced interface intentionally does not embed the unfenced interface, the documented direct wiring was not type-compatible.

Added `HostArgumentTransactionAtomicFencedMutationAdapterBridge`, a combined coordinator interface. The bridge now implements both interfaces:
- `ObserveMutation` delegates to the Host adapter with boundary validation.
- `ApplyMutationWithFencingEpoch` derives the stable idempotency key and delegates with the supplied positive epoch.
- `ApplyMutation` always fails closed, preventing accidental use through the non-lease recovery path.

The constructor now returns the combined interface, making direct use with `NewHostArgumentTransactionMutationBatchRecoveryCoordinatorWithLeaseStore` type-safe without adding an unfenced escape hatch.

## End-to-end recovery test

Added `TestAtomicHostCommitBeforeReceiptPublicationRecoversAcrossLeaseHandoff`:
1. Uses the real file-backed manifest, receipt, and recovery lease stores.
2. Uses the memory operation registry and the atomic Host conformance fixture.
3. Simulates Host state + Host idempotency receipt commit followed by a caller-visible cancellation before GoVBA can publish the terminal Applied receipt.
4. Confirms the first GoVBA receipt remains Applying at epoch 1 while the Host effect has occurred once.
5. Runs recovery again after lease handoff to epoch 2.
6. Confirms fresh observation recognizes ExpectedAfter, advances the GoVBA receipt to Applied at epoch 2, and does not repeat the Host effect.

Added `TestAtomicFencedAdapterBridgeRejectsUnfencedApply` to prove the ordinary Apply entry point cannot mutate Host state.

## Validation boundary

The integration uses production file-backed GoVBA stores and a test-only in-memory Host adapter. It validates cross-component recovery and lease handoff, but it does not prove a production database's transaction durability or Office/COM atomicity.

The current GitHub Actions jobs have been failing before runner assignment (empty runner name, no steps). A local clone/test attempt could not reach GitHub because this execution environment has no DNS/network access. Formatting, Go tests, race, vet, and Windows Automation therefore remain unverified.


## Additional fencing correction

The integration scenario exposed another important boundary condition: a successor may observe `ExpectedAfter` and therefore skip the Host Apply call. If it does so, the Host never learns the successor's newer epoch; a delayed request from the previous owner could still carry an epoch the Host has not yet been taught to reject.

For lease-backed recovery, the executor now performs the fenced Host Apply even when the observed state is already `ExpectedAfter`. The Host transaction must treat this as a business no-op while advancing its fencing high-water and reconciling the idempotency receipt atomically. The integration test now asserts that successor recovery advances the Host ledger epoch to 2 while keeping the effect count at one.


## Explicit Host fencing barrier

A no-op mutation call is not sufficient to fence every recovery path: a successor can encounter only terminal Applied receipts and return before visiting any mutation. Added the `HostArgumentTransactionFencingEpochAdvancer` capability and exposed it through the atomic bridge. The lease-backed batch coordinator invokes it immediately after validating and advancing the GoVBA lease epoch, both during prepared-batch recovery and before commit-decision auditing.

The Host must serialize this barrier with its fenced mutation method. Once the barrier returns, any delayed lower-epoch mutation must be rejected even if the successor performs no business mutation. The conformance fixture implements a monotonic barrier, and `TestAtomicFencedHostLedgerEpochBarrierIsMonotonic` covers equal-epoch retry and stale-epoch rejection. The end-to-end test now performs a third recovery with an already Applied receipt and verifies the Host high-water still advances to epoch 3 without another effect.


Lease-backed coordinator construction now requires this capability in addition to the fenced mutation interface. This prevents an adapter from silently entering the lease-backed path without a way to publish the new epoch before terminal-receipt short-circuits. The batch test adapter was updated to model the same barrier.

Added `TestAtomicFencedHostLedgerBarrierRejectsDelayedMutation` to prove a former owner carrying epoch 1 is rejected after the Host has independently accepted epoch 2, without changing target state or producing an effect.
