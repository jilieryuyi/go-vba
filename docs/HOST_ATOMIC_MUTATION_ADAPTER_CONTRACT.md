# Host atomic mutation adapter implementation contract

Status: implementation guidance for Host adapter authors
Date: 2026-12-10

## 1. Two persistence domains; do not conflate them

GoVBA's `HostArgumentTransactionMutationReceiptStore` records recovery progress (Applying, Applied, Conflict), the last observed state, and the recovery fencing epoch. Its file-backed implementation is a local append-only journal.

The Host's idempotency receipt is different. It is the authoritative proof that a particular Host mutation key was accepted and committed with the Host state change. It must be stored in the same transaction/atomic commit boundary as the actual Host mutation. A GoVBA receipt journal entry cannot make an arbitrary Office/COM or database side effect atomic.

The adapter contract in `HostArgumentTransactionAtomicFencedMutationAdapter` is the boundary between these two domains.

## 2. Required key and scope

Use `HostArgumentTransactionMutationIdempotencyKey(request, mutation)` unchanged. It binds:
- DomainIdentity;
- OperationID;
- Fingerprint;
- Sequence.

The Host receipt table/index must scope the key to the Host mutation domain and retain a canonical mutation-content digest. Do not silently accept a duplicate key with a different digest. The digest should cover the complete immutable mutation semantics, including target identity, operation kind, expected-before and expected-after values, and any payload that affects the side effect.

Do not key only by process ID, goroutine, lease token, object pointer, or transient workbook/session handle.

## 3. Database transaction algorithm

For a relational database adapter, use one transaction with a uniqueness constraint on the idempotency key and a durable operation fencing high-water record. A representative algorithm is:

1. Begin a transaction at an isolation level that supports the required row locks/conditional writes.
2. Lock the operation-scoped fencing row (or perform an atomic compare-and-set update).
3. Reject if the supplied epoch is below the stored high-water; advance the high-water if it is newer.
4. Look up the idempotency receipt by key under the transaction.
5. If found, compare the stored mutation digest. Reject a mismatch; otherwise return the previously committed result without repeating the mutation.
6. Lock/read the target state and compare it with ExpectedBefore / ExpectedAfter.
7. If it equals ExpectedAfter, still execute the fenced Host transaction: advance the Host epoch high-water and record/reconcile the idempotency receipt atomically, but do not repeat the business side effect.
8. If it equals ExpectedBefore, apply the mutation and insert the receipt in the same transaction.
9. If it equals neither, abort the mutation and return a conflict. Do not publish a success receipt.
10. Commit. Only after commit may the adapter report success.

The fencing check, target compare, mutation, and receipt insert must not be split across transactions. A preflight epoch check in GoVBA is not a substitute for Host-side enforcement.

Illustrative schema constraints (adapt types and names to the Host):

```sql
CREATE TABLE host_operation_fence (
    domain_id TEXT NOT NULL,
    operation_id TEXT NOT NULL,
    fingerprint TEXT NOT NULL,
    high_water_epoch BIGINT NOT NULL,
    PRIMARY KEY (domain_id, operation_id, fingerprint)
);

CREATE TABLE host_mutation_receipt (
    idempotency_key CHAR(64) PRIMARY KEY,
    domain_id TEXT NOT NULL,
    operation_id TEXT NOT NULL,
    fingerprint TEXT NOT NULL,
    sequence BIGINT NOT NULL,
    mutation_digest CHAR(64) NOT NULL,
    result_token TEXT,
    committed_at TIMESTAMP NOT NULL
);
```

The uniqueness constraint is essential. An application-level SELECT followed by an INSERT without a unique constraint/transactional lock is racy.

## 4. Lease acquisition fencing barrier

The atomic Host adapter also exposes `AdvanceFencingEpoch(ctx, request, epoch)`. The lease-backed GoVBA coordinator invokes this after validating the active lease and advancing its own operation registry, before it inspects receipts or attempts a commit decision.

This call must atomically and durably advance the Host's operation-scoped epoch high-water mark, be idempotent for the current epoch, and reject a lower epoch. It must serialize against `ApplyMutationWithIdempotencyKeyAndFencingEpoch` using the same Host-side fence record/lock/transactional primitive.

This barrier is necessary even when no business mutation is needed: a successor may find all receipts already Applied and otherwise return without contacting the Host. Without the barrier, the Host may never learn the successor epoch and could still accept a delayed request from the former owner.

## 5. Error and retry semantics

- Stale epoch: reject without changing target state.
- Same key + same digest: return the committed outcome; never repeat the effect.
- Same key + different digest: reject as an idempotency conflict.
- ExpectedAfter already observed: execute an atomic no-op reconciliation that advances the Host fencing high-water and records the idempotency receipt, without repeating the business effect.
- Third state: fail closed; do not overwrite it and do not create a success receipt.
- Context cancellation or transport loss around commit: outcome is ambiguous to the caller. The next recovery pass must use a fresh context, re-observe authoritative state, and retry with the exact same key. The Host receipt resolves the ambiguity.
- Receipt lookup and mutation must be scoped to the same Host domain as the target. A receipt in a separate unrelated database does not provide atomicity.

If the adapter returns a durable opaque result token to a higher layer, it must be the token stored with the idempotency receipt, not a newly generated token on replay.

## 6. Office/COM and non-transactional Hosts

Do not claim this database algorithm applies automatically to Office/COM. If a Host API cannot atomically commit both the mutation and a durable idempotency receipt, exactly-once external effects cannot be guaranteed by this interface alone.

For such Hosts, choose and document one of:
- a Host-native transaction or atomic document/package replacement that includes state and receipt;
- an idempotent operation whose effect can be safely repeated and authoritatively observed;
- an explicit at-least-once / ambiguous-outcome contract with operator reconciliation.

A process-local mutex, GoVBA receipt file, lease, or fencing check performed before a COM call does not fence delayed external calls after ownership changes.

## 7. Adapter conformance checklist

A concrete adapter is ready for integration only after tests prove:

- duplicate same-key requests return the same durable result and produce one effect;
- same-key/different-content requests are rejected;
- a delayed lower epoch cannot mutate after a higher epoch has been accepted, including after a successor acquires a lease but performs no business mutation;
- target compare, effect, and Host receipt commit atomically;
- a crash before commit leaves neither partial mutation nor success receipt;
- a crash after commit allows replay to recover the stored result without a second effect;
- concurrent processes competing for one key produce one commit;
- ExpectedAfter is reconciled as a no-op; a third state fails closed;
- tests run against the actual database/Host implementation, not only an in-memory mock.

The in-memory fixture in `host_argument_transaction_atomic_fenced_mutation_adapter_conformance_test.go` is a fast behavioral model. It does not prove durability, crash recovery, cross-process atomicity, or Office/COM guarantees.


The GoVBA bridge implements both coordinator adapter interfaces and is directly compatible with the lease-backed batch coordinator. Its unfenced ApplyMutation method fails closed; only the epoch-bearing method can reach the Host.
