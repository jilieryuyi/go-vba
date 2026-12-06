# 2026-12-07 — Concurrent WAL appends across instances

## Change

Added `TestHostArgumentTransactionRegistryWALConcurrentInstancesAppendUniqueSequences`.

The regression opens two WAL handles for the same path, distributes concurrent append calls across eight workers and both handles, and verifies:

- every append succeeds;
- the journal assigns each append a unique sequence;
- the complete sequence range is contiguous;
- replay from either handle observes all durable entries in order.

This covers the shared process-local path lock under actual concurrent contention, complementing the existing sequential multi-instance refresh test.

## Validation

The test is committed but has not been executed in this environment. GitHub Actions must run the Go test suite before this change is considered verified.
