# Host-boundary fencing requirement for commit-decision recovery

Date: 2026-12-08

## Review finding

The first lease-aware commit-recovery implementation fenced registry transitions but accepted the legacy publisher signature, which did not receive the lease ownership token or fencing epoch. A registry check cannot prevent a stale publisher from performing an external Host write before its later registry transition is rejected.

## Correction

- Introduced `HostArgumentTransactionFencedRecoveryPublishFunc`, passing the operation request, unforgeable lease ownership token, and fencing epoch to the Host publisher.
- `RecoverCommitDecisionWithLease` now requires the lease store to implement both active-lease validation and durable epoch high-water lookup.
- Before invoking the Host callback, the coordinator validates the active token/epoch, checks the lease-store high-water mark, and publishes the same epoch to the fenced operation registry.
- The callback contract explicitly requires atomic enforcement of token and epoch at the actual Host mutation boundary, as well as idempotency by stable OperationID.
- Updated success and handoff tests. The cross-handle stale-owner test now verifies that the delayed owner's Host write is rejected by active-lease validation after owner 2 takes epoch 2.

## Safety boundary

Preflight validation by GoVBA is not a substitute for Host-side enforcement: ownership can change between a preflight check and a Host mutation. The Host adapter must check the fencing token/epoch as part of the mutation's own serialization or transaction boundary. Registry fencing then independently prevents stale state publication.

## Validation

Changes are committed, but formatting and test execution remain unverified while GitHub Actions jobs fail before runner allocation.
