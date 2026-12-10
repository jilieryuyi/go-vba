# Concurrent atomic Host mutation deduplication (2026-12-10)

## Change

Added `TestAtomicMutationAdapterConcurrentDuplicateRequestsApplyOnce` to the reusable atomic Host adapter regression suite.

The test launches 16 goroutines simultaneously with the same operation request, mutation payload, ownership token, and fencing epoch. The Host test store serializes the transaction boundary and must:

- accept every retry under the current owner;
- derive the same stable idempotency key for every request;
- apply the Host side effect exactly once;
- preserve the expected final state and accepted owner epoch/token.

The test distinguishes serialized request attempts from actual side effects: all 16 calls enter the Host transaction model, but only one state transition is allowed.

## Scope

This is deterministic in-process concurrency coverage of the atomic-store contract. It is not a substitute for a database-backed transaction implementation, process-level crash recovery, or a real Office Host integration. The production Host must atomically persist fencing validation, idempotency outcome, compare-and-apply, and the side effect in its own resource transaction.

## Commit

- `38305c5` — add concurrent duplicate-request regression.

## Validation

No passing test result is claimed until Go Actions or another actual Go runner executes the focused test and the full suite. Existing Actions failures with missing job steps/logs remain non-diagnostic.

## Next

1. Add concurrent stale-owner versus successor-owner races against the same atomic Host store.
2. Add deterministic failure injection for the Host commit-success / receipt-publication-failure window.
3. Add process-reopen coverage proving the Host idempotency outcome survives process restart.
