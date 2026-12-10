# Concurrent WAL registry recovery-owner fencing — 2026-12-10

## Regression added

Added `TestWALRegistryConcurrentHandlesFenceStaleRecoveryOwner` to `host_argument_transaction_registry_wal_adapter_test.go`.

Two independently opened WAL Registry handles share one journal:

1. The first handle reserves the operation and publishes epoch 1.
2. The second handle publishes epoch 2 while the first handle's in-memory cache remains stale.
3. Both handles race to transition Prepared to CommitDecided using their respective epochs.
4. The epoch-1 attempt must return `ErrHostArgumentTransactionMutationReceiptStaleEpoch`.
5. The epoch-2 attempt must succeed, and a subsequent read through the old handle must refresh to epoch 2.

This checks the registry's shared-path read/modify/write serialization and refresh behavior under a concurrent stale-owner attempt, rather than only sequentially invoking two handles.

## Scope and validation

This remains an in-process, multi-handle Registry test. The WAL's cross-process writer lease and external Host side-effect atomicity are separate boundaries and are not proven by this regression.

No local test execution or passing CI claim is implied.
