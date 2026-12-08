## P10-3 — Environment DispatchReference lease integration

- [x] Connect Environment-backed dispatch references to the optional write-lease capability.
- [x] Fence Environment.Close against active dispatch write leases without blocking reentrant Host callbacks.
- [x] Route direct DispatchReference.Write through the same lease path and add lifecycle regression tests.
- [x] Add per-cell monotonic revision tracking to the variable assignment path and atomic dispatch value/revision snapshots.
- [x] Recheck the captured revision under the exclusive Environment dispatch write lease before publishing.
- [ ] Extend revision guarantees to every direct/proxy storage mutation path and establish general Environment concurrency semantics.
- [ ] Extend lease coverage to proxy l-values and validate native adapter conformance under concurrent invalidation.
- [ ] Run focused Windows/amd64 tests and complete Go 1.23 Linux/Windows suites on functioning runners.

# Development plan addendum — DispatchReference lease adapter inventory

Date: 2026-12-09

## P10-3 — production caller-storage lease integration

- [x] Define the optional lease's exact scope and distinguish it from IDispatch pointer ownership and multi-argument transaction atomicity.
- [x] Specify adapter semantics for atomic acquisition versus invalidation, same-target writes, deterministic Close, COM apartment affinity, and partial-write reporting.
- [x] Record the current evidence boundary: Windows native callback routing is covered by a fixture, not a production adapter.
- [ ] Inventory every concrete production `DispatchReference` implementation and classify its backing storage and lifetime.
- [ ] For each eligible implementation, add lease acquisition/write/Close with apartment-safe synchronization and deterministic cleanup.
- [ ] Add native conformance tests for concurrent invalidation, rebinding, Write/Close failure, and compensation.
- [ ] For ineligible implementations, document why lifecycle validation plus legacy Write remains the correct contract.
- [ ] Run focused Windows/amd64 tests and the complete Go 1.23 Linux/Windows suites on functioning runners. A runner-allocation failure is not a test result.

## Batch ByRef writeback

- [x] Add a storage-domain batch lease capability for references that can share one exclusive commit boundary.
- [x] Implement one-lock batch writeback for variables owned by the same Environment.
- [x] Validate all captured revisions under the batch lease before the first write.
- [x] Restore attempted writes in reverse order under the same lease and retain failed compensation for retry.
- [ ] Define coordinated multi-domain transactions for references spanning multiple Environments or Host storage domains.


## Cross-domain ByRef transaction coordination — lock-order groundwork

- [x] Define an optional process-local stable total-order key for batch storage domains.
- [x] Assign unique monotonic order keys to interpreter Environments and expose them through Environment DispatchReferences.
- [ ] Group staged bindings by storage domain and acquire all batch leases in ascending order, releasing in reverse order on every path.
- [ ] Revalidate every captured revision after all leases are held and before the first write.
- [ ] Compensate writes across domains in global reverse publication order and retain retryable failures.
- [ ] Define panic, partial-acquisition, close-error, duplicate-key, and unsupported-provider behavior.
- [ ] Add deterministic multi-domain deadlock/race/fault-injection tests and run them on functioning Go 1.23 Linux/Windows runners.

## Cross-domain ByRef transaction coordination — ordered batch coordinator

- [x] Group staged bindings by comparable storage-domain identity.
- [x] Require stable non-zero unique order keys for multi-domain batch coordination.
- [x] Acquire all domain leases in ascending order; release acquired leases in reverse order after partial acquisition failure.
- [x] Recheck all captured revisions across domains before the first write.
- [x] Publish in argument order and compensate attempted writes in global reverse order while leases remain held.
- [x] Add tests for deterministic acquisition order and partial acquisition rollback.
- [x] Add cross-domain write-failure and rollback-failure/retry coverage with deterministic per-reference fault injection.
- [x] Add cross-domain batch lease Close error and panic coverage; retain all published destinations as retryable compensation after release begins.
- [ ] Define durable retry semantics for compensation across multiple domains and validate native Host adapter participation.
- [ ] Run Go 1.23 Linux/Windows suites and Windows native Automation tests on functioning runners.

- [x] Snapshot each binding's resolved batch-domain object once; do not re-call mutable identity providers during revision checks, publication, or in-lease compensation.
- [x] Add regression coverage proving domain identity callbacks are not re-entered after acquisition planning.

- [x] Contain cross-domain batch Write callback panics and verify reverse compensation restores every published destination.
- [x] Contain compensation callback panics, retain the affected binding as retryable work, and verify RetryCompensation can discharge it.

- [x] Verify a provider that returns a non-nil partially acquired batch lease together with an acquisition error is still closed in reverse order, and preserve both acquisition and Close errors.

- [x] Contain a panic during a later cross-domain batch lease acquisition, release earlier acquired leases in reverse order, and verify no writes begin.
- [x] Document adapter cleanup responsibility when acquisition panics and the runtime's at-most-once Close behavior after uncertain release.

## Dispatch reference set concurrency boundary

- [x] Serialize WriteBack, Discard, RetryCompensation, Status, and Bindings through a per-set mutex so competing lifecycle operations cannot publish or compensate concurrently.
- [x] Add deterministic regression coverage proving concurrent WriteBack calls perform at most one host publication.
- [x] Document that callbacks run under the lifecycle lock and must not re-enter the same set; Cell editing must finish before WriteBack begins.
- [x] Add deterministic WriteBack-versus-RetryCompensation serialization coverage: a retry queued during an in-flight compensation runs only after WriteBack records the failed restoration.
- [ ] Run the race detector and focused runtime tests on a functioning runner.

- [x] Add deterministic WriteBack-versus-Discard serialization coverage.
- [x] Add deterministic concurrent RetryCompensation coverage proving a pending restoration is published only once.
- [ ] Define and test cross-set synchronization for adapters that expose the same caller storage through distinct Reference wrappers; the per-set mutex does not provide this guarantee.

- [x] Add a cross-set regression fixture where distinct reference wrappers share one adapter batch-domain identity and underlying mutex; verify leases never overlap across independent sets.
- [x] Specify that batch-domain identity, lock order, and exclusive-lock semantics are stable across wrapper instances and Set boundaries.
- [ ] Audit single-reference lease adapters and native Automation adapters to ensure they use the same underlying storage lock as their batch-domain capability.
- [ ] Run cross-set tests under `go test -race` and on Windows native Automation CI.

## Single-reference and batch lease lock unification

- [x] Audit the Environment-backed adapter: both single-reference and batch leases acquire the same Environment `dispatchMu` exclusive lock.
- [x] Add an interpreter integration regression proving a single lease blocks a batch lease and a batch lease blocks a single lease for the same Environment.
- [ ] Extend the audit to proxy l-values and native Automation adapters; distinguish Environment lifecycle locking from external caller-storage synchronization.
- [ ] Execute focused interpreter/runtime tests and race detector on functioning Linux and Windows runners.


## Environment Close lease fencing

- [x] Verify Environment.Close rejects teardown while a single-reference write lease is active.
- [x] Verify Environment.Close rejects teardown while a batch write lease is active.
- [x] Verify both lease types release the same lifecycle lock and permit a subsequent Close.
- [x] Verify closed Environments reject new single and batch lease acquisition.
- [ ] Execute focused interpreter tests, full Go 1.23 Linux/Windows suites, and race detector on functioning runners.


## Deterministic cross-set lease exclusion

- [x] Strengthen the cross-set shared-domain test with explicit attempt/acquisition signals.
- [x] Assert the second set is blocked while the first set owns the shared domain lease, before releasing the first lease.
- [ ] Execute focused runtime tests and race detector on a functioning runner.
