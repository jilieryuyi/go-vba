# Concurrent fencing high-water and scope-isolation tests

Date: 2026-12-10

This increment adds two focused conformance tests to the atomic Host ledger fixture.

## Concurrent barriers converge monotonically

Sixty-four goroutines concurrently publish epochs 1 through 64 for one operation. The maximum epoch must always be accepted, lower epochs may either commit before a higher epoch or be rejected as stale, and the final high-water must equal 64. Barrier-only contention must not create business effects or idempotency receipts.

This checks the important distinction between a monotonic high-water register and a last-writer-wins value: scheduling must never allow an older epoch to overwrite a newer one.

## Fencing is operation-scoped

A barrier advanced for one operation must not fence an independent operation, even when both operations target the same logical Host location. The test verifies that the second operation can still apply its own epoch-1 mutation.

## Evidence boundary

Both tests exercise the in-memory mutex-backed fixture. They improve the executable contract model but do not establish database isolation, multi-process durability, or Office/COM atomicity. Those remain obligations of each concrete Host adapter.
