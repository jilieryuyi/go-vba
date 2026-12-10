# Delayed recovery worker takeover race

Date: 2026-12-10

## Change

Added `host_argument_transaction_mutation_batch_delayed_worker_race_test.go` with `TestDelayedRecoveryWorkerCannotPublishAfterSuccessorConflict`.

The test deliberately captures an epoch-1 ExpectedBefore Host snapshot and then pauses before returning that observation to the coordinator. The successor therefore runs while the predecessor is holding a genuinely stale observation result. An external supervisor invalidates the old lease, an epoch-2 successor acquires ownership, and the Host state is changed to an unexpected third state. The successor reconciles and durably publishes Conflict.

The stale worker is then resumed. Its Host mutation boundary validates the active lease token/epoch and refuses the old owner. Its later attempt to publish a receipt is rejected by the epoch-guarded receipt store. The test finally reloads the durable journal and verifies that the successor's Conflict receipt remains unchanged.

This is an adversarial delayed-continuation test, not a claim that the library can independently determine whether a process is dead. Lease removal still requires explicit external verification.

## Validation

The test is committed but has not been executed locally. Inspect its own Actions run and runner/job details; previous workflow failures occurred before useful test-step evidence was available.
