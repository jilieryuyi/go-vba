# Development plan addendum — Host fencing barrier race

Date: 2026-12-10

## Work item: serialize lease handoff against delayed Host mutations

- [x] Race an epoch-1 mutation against publication of epoch 2 through the atomic adapter bridge.
- [x] Accept either valid linearization order: the old mutation commits before the barrier, or it is rejected after the barrier.
- [x] Require every epoch-1 retry issued after the barrier returns to fail with `ErrHostArgumentTransactionMutationStaleFencingEpoch`.
- [x] Assert the Host high-water remains at epoch 2 and no more than one business effect is committed.
- [ ] Run the focused test repeatedly under Go 1.23 and `go test -race`.
- [ ] Validate the same ordering against a concrete transactional Host adapter; the mutex-backed fixture is not cross-process evidence.

Implementation: `host_argument_transaction_atomic_fenced_mutation_adapter_conformance_test.go`.

Detailed record: [Fencing barrier and delayed mutation race regression](DEVLOG_2026-12-10_FENCING_BARRIER_DELAYED_MUTATION_RACE.md).

## Acceptance boundary

The barrier does not retroactively cancel a request that linearized before the barrier. The required safety property is that no lower-epoch request can commit after the higher-epoch barrier has returned. A production adapter must serialize both operations against the same durable operation-fence record or equivalent atomic primitive.
