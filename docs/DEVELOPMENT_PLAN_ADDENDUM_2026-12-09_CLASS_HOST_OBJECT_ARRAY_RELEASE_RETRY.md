# Host typed object-array CAS conflict: failed Release retry

## Scope

Strengthen the Host typed object-array ownership regression so it covers a failed Automation Release while unwinding a version-conflicted staged replacement.

## Scenario

- The Class procedure stages a ByVal-owned Customer replacement into a Host typed object array.
- The versioned Host wrapper injects a concurrent replacement and rejects the stale CAS.
- The first Release of each of two distinct staged Customer references fails once; the invocation must preserve both the CAS conflict and aggregated cleanup failures.
- Class instance and EvaluationContext teardown must retry the retained cleanup obligation.

## Assertions

- The Host version conflict remains discoverable with errors.Is.
- The injected Release failure is also discoverable; it is not hidden by the primary CAS error.
- The Host transaction still acquires/releases one Lease, snapshots once, attempts one CAS, and performs no legacy write.
- Context teardown retries the failed Release, and final owned-reference acquisition/release counts balance after original Host arrays are released.

## Validation

The regression is committed but has not been executed in this environment. Do not interpret it as evidence that focused tests, the full suite, race detection, vet, or Windows Automation pass.


## Multi-element extension

The regression now stages two distinct Customer replacements into separate array elements. Each replacement has its own one-shot Release failure, and the test requires both cleanup obligations to be retried during context teardown before ownership counts balance.


## Begin snapshot cleanup after source-cell closure

A partial Begin failure can race with source-cell closure. If releasing a partially-created snapshot fails after the source cell has already completed Close, directly appending the snapshot to the closed cell's pending queue can strand the obligation until another caller explicitly retries cleanup.

The runtime now transfers this obligation through `retainPendingOwner`, which deduplicates it and immediately retries when the cell is already closed. A regression constructs the terminal-state ordering directly and verifies that the initial Release error remains observable while the immediate retry drains the pending queue.
