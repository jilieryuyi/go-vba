# Host idempotency ledger reopen regression (2026-12-10)

## Change

Added `host_argument_transaction_mutation_atomic_adapter_persistence_test.go` with a restartable Host-store contract fixture and:

- `TestAtomicMutationAdapterRestoresIdempotencyLedgerAcrossStoreReopen`

The test performs one mutation through the atomic adapter, discards the original store and adapter objects, opens a fresh store and adapter from the same Host-owned durable snapshot, and retries the same mutation under a successor fencing epoch.

It asserts:
- the persisted idempotency outcome is restored by the new store instance;
- the successor can advance the fencing epoch;
- the original side effect is not replayed;
- the authoritative Host state remains ExpectedAfter.

The fixture also persists the newer epoch when a duplicate idempotency outcome is returned. This models the requirement that fencing advancement and idempotency lookup belong to the same Host transaction.

## Scope and limitations

This is a sequential reopen test using a file-backed test fixture. Its mutex models a single Host transaction boundary within one process; it does not prove cross-process locking, database crash consistency, Office document durability, or a production Host implementation. Production adapters must implement the same invariants using their actual durable transaction primitive.

The earlier receipt-publication-failure test remains a separate executor-level recovery test. Together, the tests now cover receipt journal reopen and fresh Host-store/adapter reconstruction, but not a forcibly terminated OS process.

## Validation

No Go test, race-detector, or CI success is claimed without an actual runner result.
