# Lease-fenced commit decision recovery

Date: 2026-12-08

## Gap

The original operation recovery coordinator performed its state transitions through the unfenced registry API. The mutation-batch recovery coordinator already acquired a cross-process operation lease and used the lease's fencing epoch, but commit-decision recovery did not have an equivalent entry point.

## Implementation

- Added `RecoverCommitDecisionWithLease` while preserving the existing API.
- The method validates the durable operation and returns immediately for an already committed operation, without allocating another lease epoch.
- For recoverable CommitDecided or Unknown-with-recorded-decision operations, it acquires the operation-scoped lease.
- It requires a positive lease fencing epoch and a registry implementing `HostArgumentTransactionFencedOperationRegistry`.
- It publishes the acquired epoch through `AdvanceFencingEpoch` before invoking the Host publisher.
- An internal registry adapter routes every subsequent state transition through `CompareAndTransitionWithFencingEpoch` using that exact epoch.
- The lease remains held until the state transition finishes and is released on success and failure.

## Tests added

- Successful recovery observes the published epoch inside the publisher and commits with that epoch.
- A terminal retry does not allocate another epoch or invoke the publisher.
- A lease whose epoch is older than the registry high-water mark is rejected before Host publication.
- Publisher failure leaves Unknown with the irreversible commit-decision marker and releases the lease.

## Contract

The recovery API requires `HostArgumentTransactionFencedRecoveryPublishFunc`, which receives the active ownership token and fencing epoch. The callback must validate/enforce both atomically at the actual Host mutation boundary and remain idempotent by stable OperationID. The coordinator independently validates the active lease and durable lease-store high-water epoch before starting publication, then uses exact-epoch registry transitions. Registry fencing alone cannot undo an external Host write that was already accepted; callbacks must reject stale ownership at the Host boundary.

## Validation

Source and tests were committed. Go formatting and execution still require a functioning CI runner; runner-allocation failures must not be reported as test passes.
