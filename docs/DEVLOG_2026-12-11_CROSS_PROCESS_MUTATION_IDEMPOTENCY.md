# Development log — Cross-process mutation idempotency

Date: 2026-12-11

## Change

Added `host_argument_transaction_mutation_idempotency_process_test.go` with `TestConcurrentCrossProcessDuplicateMutationAppliesExactlyOnce`.

The test acquires one durable operation lease in the parent process and starts two independent child test processes. Both receive the same lease token and epoch, construct the same operation request and mutation, derive the stable idempotency key through the production adapter, and race to the same file-backed Host transaction boundary.

The test Host store serializes its durable record with the repository's cross-process recovery gate. Under that lock it validates the current ownership token and epoch, checks the durable idempotency-key set, performs the compare-and-apply once, and atomically persists the state and key together.

Assertions verify:
- both child processes reach the Host atomic transaction;
- both derive the same idempotency key;
- both calls return success;
- the Host side effect count is exactly one;
- the idempotency key and ExpectedAfter state are durable together.

This is a process-level contract test for the reusable adapter. The file-backed Host implementation is a test fixture, not a production database adapter. Real Host integrations must implement the same transaction semantics using their own durable transaction or equivalent resource-owner serialization primitive.

## Existing epoch persistence coverage

The lease tests already cover epoch increments across release/reacquire, rejected contenders not advancing the epoch, cancellation after publication consuming an epoch, and verified stale-lease cleanup preserving the high-water mark. This round therefore adds the missing concurrent cross-process duplicate-side-effect scenario rather than duplicating those unit cases.

## Commits

- `6096c3c` — initial concurrent cross-process idempotency test.
- `e93816d` — simplify child-process harness.

## Validation

GitHub Actions is the execution authority for Linux and Windows. Prior runs have reported failure while exposing no runner or step records, with no downloadable logs or artifacts. This change has not been locally executed in this environment; do not interpret submission as a passing test. The new test must be verified on both operating systems.
