# Atomic fenced Host adapter conformance fixture

Date: 2026-12-10

## Change

Added an executable, test-only Host ledger model for the explicit idempotency-key and fencing-epoch adapter contract.

The fixture models a single Host transaction boundary around:
- operation-scoped fencing high-water;
- idempotency-key receipt lookup and content binding;
- ExpectedBefore / ExpectedAfter comparison;
- Host state mutation;
- receipt persistence.

The fixture uses a mutex and in-memory maps. It is deliberately not presented as a durable production adapter, a cross-process store, or an implementation for arbitrary Office/COM side effects.

## Conformance scenarios

- Replaying the same stable key returns success without repeating the modeled effect.
- Reusing a key for different mutation content is rejected.
- A state already at ExpectedAfter is reconciled without repeating the effect.
- A third/unexpected state fails closed without publishing a success receipt.
- A lower fencing epoch is rejected after a newer owner has committed.
- Twenty-four concurrent retries of one key produce exactly one modeled effect and one receipt.

## Integration boundary

A real database adapter should put the epoch check, unique idempotency receipt, expected-state compare, business mutation, and receipt write in one database transaction. An Office/COM adapter must use an equivalent transaction/atomic primitive provided by the actual Host; GoVBA cannot manufacture atomicity around arbitrary external calls.

## Validation

The fixture and tests were added, but gofmt, focused tests, full tests, race, vet, and Windows Automation have not been executed in this environment. CI results are not yet available.
