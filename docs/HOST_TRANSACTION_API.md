# Host Argument Transaction API — Contract and Implementation Notes

> Status: the public capability, interpreter bridge, and Session transaction execution are implemented in source. The contract below remains normative; production-adapter certification and Go 1.23 test/race verification are pending. The in-memory conformance adapter is a test fixture, not a production Office adapter.

## 1. Scope and compatibility

The API belongs to the public GoVBA Host ByRef boundary. It coordinates atomic access to Host-owned argument locations; it does not implement an Office object model, workbook/document storage, or a second Office kernel. The embedding application's existing Go Office kernel remains the authority for those objects and their storage.

Existing HostArgumentReference, HostArgumentReferenceIdentity, HostArgumentLease, and VersionedHostArgumentReference remain source-compatible. Transaction support is an optional capability. Adapters that do not opt in continue through the existing read/stage/write-back and compensation path.

## 2. Negotiation unit

Negotiation happens once per outermost InvokePublicProcedureWithHostArguments call, after argument binding and alias identity capture, but before any Host value read and before VBA execution.

Every unique canonical ByRef location must provide a transaction descriptor. The descriptor contains:

- Coordinator identity: stable, non-empty identity for the transaction coordinator implementation/domain.
- Transaction domain identity: stable, non-empty identity for the atomicity boundary (for example, one document transaction domain).
- Location identity: stable, non-empty, domain-local identity for the concrete Host storage location.

All unique locations must agree on coordinator identity and transaction domain. Aliases with the same existing ArgumentReferenceIdentity are represented once and must resolve to the same transaction location. A location identity must not be inferred from a Go wrapper pointer or from a VBA variable name.

## 3. Opaque location handles

The interpreter passes location descriptors/handles to the coordinator, never raw ArgumentReference objects, Session internals, VBA variables, or Office object pointers. The handle is an opaque adapter-owned token scoped to one coordinator and transaction domain. The coordinator alone resolves it to storage.

Location identity is not globally meaningful. It must not be compared across coordinators or domains. Diagnostic output should redact or hash identifiers when adapters consider them sensitive.

## 4. Coordinator and transaction lifecycle

The coordinator begins one transaction over the complete deduplicated location set. The returned transaction owns the snapshot and staged overlay for that set. The minimal lifecycle is:

1. Begin: atomically establish the declared read snapshot; no Host-visible writes. If initialization fails after allocating resources, the adapter may return a non-nil transaction handle together with the error. GoVBA preserves that handle, calls Close exactly once, and does not call Rollback because Begin did not successfully open a transaction.
2. Read: return values from that snapshot, then overlay staged writes (read-your-writes).
3. Stage: replace the pending value for a declared location; do not publish it.
4. Commit: publish every staged location at one atomic boundary, or publish none.
5. Rollback: discard all staged changes; a rollback error means external state may be unknown unless the adapter contract proves otherwise.
6. Close: release transaction resources after a terminal Commit/Rollback outcome. Close failure must not rewrite the recorded commit outcome.

Commit and Rollback are mutually exclusive terminal operations. Reusing a terminal transaction is an error. Commit with active Savepoints is rejected without silently releasing them.

## 5. Savepoint and nested invocation rules

Ordinary nested VBA Sub/Function/Property calls do not create transaction Savepoints. They share the outer Host invocation's working values and final commit boundary.

The current EvaluationContext explicitly rejects synchronous re-entry through the Host ByRef public entry point. The first production transaction API must preserve that fail-fast behavior. Savepoint support is therefore not exposed as a general-purpose way to nest calls on the same Session.

If future adapters support a genuinely nested Host transaction participant through a separate invocation context, Savepoint semantics are:

- Savepoint creation captures the parent's staged overlay.
- Release removes the nested rollback boundary and merges nested writes into the parent overlay; it is not a Commit.
- RollbackTo restores the overlay captured by that Savepoint.
- Savepoints are strictly LIFO; released or rolled-back handles are invalid and cannot be reused.
- The outermost transaction alone may publish Host state.

## 6. Strict and compatibility modes

Default mode is compatibility-first: if any location lacks the capability, or if coordinator/domain identities disagree, use the existing non-transactional path only if the caller has not requested strict atomicity. The result must not be described as atomic.

Strict atomicity mode rejects negotiation before the first Host value read and before VBA execution. It must never partially use a coordinator transaction for some locations and legacy CAS/compensation for the rest.

An adapter that advertises the transaction capability promises all-or-nothing Commit for the declared location set. If its backend cannot provide that guarantee, it must not advertise this capability.

## 7. Interaction with existing capabilities

- ArgumentReferenceIdentity continues to define aliasing of ByRef wrappers.
- A coordinator transaction owns the isolation boundary for its complete declared location set. GoVBA does not additionally acquire independent per-location Host Leases on that path; this avoids double-locking when `Begin` obtains the same storage locks internally. Lease acquisition remains active for legacy invocations that do not negotiate a coordinator transaction.
- Versioned CAS remains available to the legacy path. A transaction path must not mix per-location CAS writes with a multi-location Commit.
- Array value and ArrayArgumentMetadata must be read/staged/committed as one logical location state.
- Existing compensation remains a fallback mechanism only; it is not a substitute for transaction Rollback.

## 8. Error model

Transaction errors must identify the phase (negotiate, begin, read, stage, commit, rollback, close), preserve the primary VBA/Host error and all cleanup errors through errors.Is/errors.As, and report whether commit outcome is known.

Required outcome distinctions:

- Begin/Read/Stage failure before Commit: no staged values may be visible; attempt Rollback and Close.
- Commit success + Close failure: WritesCommitted=true; callers must not retry the operation.
- Commit failure returned as an error: adapter guarantees no location was published; the Commit attempt is terminal, so GoVBA calls Close but must not call Rollback afterward. If Commit panics, publication outcome is unknown; GoVBA preserves the panic diagnostic and calls Close without issuing another terminal operation.
- Rollback failure: state may be unknown; preserve both primary and rollback errors.
- Panic in adapter callback: attempt cleanup, preserve panic payload, and report cleanup errors without claiming rollback success.

## 9. Public API shape (implemented)

The root package exposes optional capability interfaces, opaque descriptor values, and coordinator/transaction interfaces so external adapters can implement them. The interpreter consumes a narrow `internal/runtime` bridge and does not depend on concrete Office-kernel types. Descriptor construction, context propagation, and typed validation errors are implemented; see Sections 11–18 and the public adapter tests.

## 10. Conformance suite required before production-adapter certification

- Full capability negotiation succeeds for one coordinator/domain and deduplicated aliases.
- Missing capability and mixed coordinator/domain are rejected before any Host Read in strict mode.
- Compatibility mode falls back as one whole invocation, never per location.
- Scoped snapshot does not include undeclared locations.
- Read-your-writes and one-boundary multi-location visibility.
- Concurrent mutation of any declared snapshot location causes a safe all-or-nothing conflict.
- Array value and metadata remain coherent through Read/Stage/Commit/Rollback.
- Commit failure publishes none; Rollback and Close failures remain independently discoverable.
- Commit success followed by Close failure reports committed outcome and is never retried.
- Same-Session Host callback re-entry remains fail-fast.
- Savepoint release does not publish writes; outer Rollback discards released nested writes; stale handles and out-of-order operations are rejected.

The Session integration and contract fixtures are implemented in source. Until this suite passes on a functioning Go runner and a real embedding adapter is certified against it, the in-memory model remains a test fixture and must not be presented as production Office transaction support.

## 11. Current implementation boundary

The root package now defines the public descriptor/coordinator/transaction interfaces in `host_argument_transaction.go`, and an external-package compile/contract test demonstrates that an adapter outside the module can implement them. This was the state when this section was first written. It has since been superseded by the Session integration described in Section 30: `Session.InvokePublicProcedureWithHostArguments` now preflights descriptors, begins one transaction for the deduplicated ByRef location set, reads and stages through that transaction, and commits once.


## 12. Descriptor construction and preflight helper

The root package now provides `NewHostArgumentLocation` and `DescribeHostArgumentTransactionReference`.

- `NewHostArgumentLocation` trims the domain-local identity and rejects an empty/whitespace identity or nil (including typed-nil) opaque handle.
- `DescribeHostArgumentTransactionReference` samples the adapter descriptor once and validates that the coordinator is non-nil, its identity is non-empty, the transaction domain is non-empty, and the location has a valid identity and handle.
- Descriptor callback panics and coordinator identity callback panics are converted to `ErrInvalidHostArgumentTransaction`.
- The returned descriptor is a validated snapshot for adapter-side preflight; callers should not resample identity callbacks during the same invocation.

The helper itself remains a validation utility and does not begin a transaction. Separately, the Session invocation path now performs its own descriptor preflight and transaction negotiation as described in Section 30.


## 13. Batch descriptor preflight

The public package provides `DescribeHostArgumentTransactionSet` for adapter-side preflight of a complete ByRef reference set.

- Empty sets are rejected.
- Every reference must implement the transaction descriptor capability and pass the single-reference validation.
- All descriptors must use the same coordinator identity and transaction domain.
- Repeated domain-local location identities are deduplicated in first-seen argument order.
- A mismatch rejects the complete set; callers must not begin a partial transaction.

The helper returns validated descriptors only. It does not call `Begin`, read Host values, or change `Session` invocation behavior. The caller remains responsible for passing the complete descriptor location set to one coordinator `Begin` call.


## 14. Canonical location validation

A descriptor is normalized through `NewHostArgumentLocation` before it is returned. This ensures that descriptor implementations cannot bypass the public location constructor by returning a zero-value location or an identity containing only whitespace. Leading/trailing whitespace is removed before the descriptor is used for batch deduplication or passed to a coordinator.


## 15. Runtime bridge boundary

The interpreter-facing `internal/runtime` package now defines package-local transaction descriptor, coordinator, location, and transaction contracts. The public `govba` adapter translates these contracts without making the interpreter depend on public package types.

The bridge preserves opaque location handles and converts transaction values by cloning between public `Value` and internal `runtime.Variant`. It allows the interpreter to negotiate the capability through an optional runtime interface.

This paragraph records the bridge-only milestone at the time it was written. It has since been superseded by Section 30, which documents the completed Session execution integration.


The public-to-runtime bridge supports both scalar and Host array transaction references. For arrays, the adapter preserves the array reference and metadata capability while the transaction object exposes `ReadArray`/`StageArray`, converting and validating metadata at the boundary. The transaction coordinator is authoritative for isolation and atomicity; the legacy `VersionedHostArrayArgumentReference` compare-and-write path is not combined with a coordinator Commit.


## 16. Descriptor identity normalization

The public-to-runtime adapter trims coordinator and domain-local location identities before publishing the invocation descriptor. It rejects an empty coordinator identity, empty/whitespace domain, empty location identity, or nil opaque handle. The descriptor callback and coordinator identity callback execute inside the adapter's one-time snapshot boundary; a panic is cached as `ErrInvalidHostArgumentTransaction`.

The runtime descriptor is a normalized snapshot rather than a live view of mutable adapter metadata. Session execution consumes this descriptor during preflight; see Section 30.


## 17. Public adapter capability composition

For scalar transaction references, the public adapter composes the transaction descriptor wrapper with optional Lease, scalar Versioned, and transaction-identity wrappers. This preserves the optional method sets for external callers and tests. During an actual coordinator transaction invocation, the coordinator remains the concurrency boundary; the interpreter does not additionally acquire per-location leases or issue scalar CAS writes.

For array transaction references, the public adapter exposes the array reference, canonical transaction location identity, and descriptor. It also carries a supplied Lease wrapper for API compatibility, although the transaction execution path does not acquire an independent lease. Array values and declaration metadata are instead obtained and staged through `HostArgumentArrayTransaction`. The legacy versioned-array compare-and-write protocol is not mixed into a coordinator transaction.

This composition keeps the transaction path explicit rather than silently falling back to a second concurrency protocol. Regression coverage for scalar optional-capability composition lives in `host_argument_transaction_adapter_test.go`; array descriptor/value/metadata bridging is covered by `TestPublicHostArrayTransactionAdapterBridgesValueAndMetadata`.


## 18. Coordinator identity is a preflight snapshot

The public adapter samples `Coordinator.Identity()` while validating the transaction descriptor and stores the normalized value in the runtime descriptor. The runtime coordinator adapter's `Identity()` method returns that stored value; it does not call back into the public coordinator.

This keeps coordinator identity stable for the invocation and guarantees that one descriptor snapshot does not invoke an adapter callback again during later coordinator negotiation. It also prevents a stateful or panicking public identity callback from changing the coordinator identity after preflight.


## 19. Coordinator transaction takes precedence over per-location leases

When an invocation successfully negotiates a complete coordinator transaction, the coordinator owns the concurrency/isolation boundary for the declared location set. GoVBA therefore does not also acquire optional per-location `HostArgumentLease` callbacks for those same locations. This avoids acquiring the same underlying lock twice when the coordinator's `Begin` implementation uses those locks to establish its snapshot. The legacy Lease protocol remains unchanged for invocations that do not negotiate a coordinator transaction.

Regression coverage: `TestHostProcedureCoordinatorTransactionDoesNotAcquireDuplicateHostLease` verifies a reference that advertises both capabilities enters Begin/Commit/Close without invoking its independent Lease callback.


## 20. Failed Commit is terminal

A call to `Commit` consumes the transaction's terminal-operation slot whether it returns success or an error. On a returned error, the adapter contract guarantees that no location was published; GoVBA must not call `Rollback` after that failed Commit. It calls `Close` to release resources and returns the original Commit error together with any Close error.

If the adapter panics during `Commit`, the publication outcome is unknown. GoVBA does not attempt `Rollback`, because the panic may have occurred after publication. It attempts `Close` and reports the unknown outcome; callers must not blindly retry the VBA operation.

Regression coverage: `TestHostProcedureClosesAtomicTransactionAfterFailedCommitWithoutRollback` verifies a returned Commit error is followed by Close, not Rollback, and that no staged values are published.


## 21. Commit panic regression and retry safety

A panic from the adapter's Commit callback is not equivalent to a returned Commit error. The adapter may have panicked before or after its publication point, so the outcome is unknown. GoVBA marks the terminal attempt before calling the adapter, reports an explicit unknown-outcome diagnostic, skips Rollback, and attempts Close. The embedding application must not automatically retry the VBA operation until it has reconciled the Host storage state.

Regression coverage: `TestHostProcedureCommitPanicDoesNotRollbackAndClosesTransaction` verifies Commit panic -> no Rollback -> Close, and checks the unknown-outcome diagnostic. The fake adapter panics before publishing; this test validates interpreter cleanup, not the real adapter's post-publication crash behavior.


## 22. Begin returning a partial transaction and an error

An adapter may allocate locks, snapshots, or other resources before initialization fails. If `Begin` returns both a non-nil transaction handle and an error, GoVBA treats the transaction as not successfully opened: it does not call Rollback, but it calls `Close` exactly once to release partial resources. The original Begin error remains discoverable through `errors.Is`; a Close failure is joined without replacing it. If Begin returns no transaction handle, there is no transaction lifecycle to close.

Regression coverage: `TestHostProcedureClosesPartiallyInitializedTransactionWhenBeginReturnsError` verifies Begin(error + handle) -> Close, no Rollback, unchanged Host value, and preservation of the original Begin error.


## 23. Explicit interpreter transaction states

The interpreter tracks a Host transaction through explicit states: Active, CommitAttempted, Committed, RolledBack, and BeginFailed. Commit is accepted only from Active; the state changes to CommitAttempted before entering adapter code, then to Committed only after a successful return. Rollback is accepted only from Active and transitions to RolledBack before entering adapter code, making cleanup idempotent even if the callback panics or re-enters. A partial handle returned with a Begin error enters BeginFailed and is closed without Rollback. Close has its own once-only guard and does not overwrite the terminal outcome.

Regression coverage: `TestHostArgumentTransactionScopeEnforcesTerminalStateTransitions` verifies duplicate Rollback/Close calls do not reach the adapter more than once and Commit after Rollback is rejected.


## 24. No data operations after transaction termination

Read, ReadArray, Stage, and StageArray are valid only while the interpreter scope is Active and before Close has been attempted. The interpreter rejects these calls locally after CommitAttempted, Committed, RolledBack, BeginFailed, or Close; it does not forward invalid operations to the adapter. This prevents accidental reuse of a transaction handle after its terminal lifecycle boundary.

Regression coverage: `TestHostArgumentTransactionScopeRejectsAccessAfterClose` verifies all four data operations are rejected after Close and no staged state is changed.


## 25. Close failure after a successful Commit

A successful Commit is the publication boundary. If the subsequent Close call returns an error or panics, GoVBA reports the cleanup failure but does not Rollback and does not represent the Host write as undone. The Host values remain committed; callers must treat the invocation as "committed, cleanup failed" and must not blindly retry the VBA operation. This is distinct from a Commit error (which, under this contract, guarantees no publication) and a Commit panic (whose publication outcome is unknown).

Regression coverage: `TestHostProcedurePreservesCommittedHostValuesWhenCloseFails` verifies Commit=1, Rollback=0, Close=1, preservation of the committed Host value, and propagation of the Close error.


## 26. Deterministic transaction location set

Before Begin, the interpreter sorts the supplied ByRef input indexes, selects the first descriptor handle for each canonical location identity, deduplicates aliases, then sorts the unique location identities before passing the complete set to the coordinator. This makes both canonical-handle selection and Begin ordering deterministic and independent of Go map iteration. All aliased argument indexes are mapped back to the same canonical location descriptor.

Regression coverage: `TestBeginHostArgumentTransactionSortsAndDeduplicatesLocations` checks sorted unique identities, lowest-input-index handle selection, and alias-to-canonical mapping.


## 27. Optimistic version validation and all-or-nothing conflict handling

A coordinator may implement optimistic concurrency by capturing a version token for every declared location when Begin establishes its consistent snapshot. Immediately before publication, Commit must validate the complete declared set. If any location has changed since the snapshot, Commit returns an error and publishes none of this transaction's staged scalar values or array value/metadata pairs. The coordinator must not validate and publish one location at a time in a way that permits partial publication. The competing writer's already-published value remains intact. Version tokens are adapter-owned; GoVBA treats them as opaque coordinator implementation details.

Regression coverage: `TestHostProcedureRejectsCommitWhenHostLocationChangesAfterSnapshot` simulates a competing Host writer after two ByRef locations have been staged. It verifies the stale transaction is rejected, the non-conflicting location is not partially updated, the competing value remains visible, and the interpreter performs Rollback followed by Close. This test exercises the interpreter against a version-aware fake coordinator; it is not a substitute for concurrent stress tests of a production adapter.


## 28. Snapshot isolation and mixed scalar/array atomicity

Begin must capture one logically consistent snapshot for every declared location. Subsequent reads in that transaction must use the captured snapshot rather than re-reading mutable Host storage. Reads must also observe the transaction's own staged writes. This applies to array values and their declaration metadata as a single logical state: ReadArray observes the Begin snapshot until StageArray replaces both value and metadata, after which it observes that staged pair.

Commit must validate the versions of all declared locations before publishing any staged scalar or array state. A conflict on a scalar location must therefore prevent publication of a staged array value and its bounds/default metadata, and vice versa. This requirement is independent of whether the adapter uses locks, version counters, compare-and-swap, or another mechanism; the adapter owns the implementation.

Regression coverage now includes `TestAtomicHostTransactionUsesBeginSnapshotAndReadYourWrites` and `TestAtomicHostTransactionConflictDoesNotPartiallyPublishScalarAndArray`. These deterministic fake-coordinator tests verify snapshot reads, read-your-writes, and preservation of the original array value plus metadata when a scalar version conflict rejects a mixed transaction. They do not replace production-adapter concurrency and race testing.


## 29. Overlapping and disjoint concurrent transactions

Two transactions whose declared location sets overlap may both begin from the same version, but after one publishes a write to the shared location, the other transaction's stale Commit must fail without overwriting the winner. Transactions whose declared location sets are disjoint must not conflict merely because another transaction committed elsewhere in the same Host domain; each must validate the versions of its own declared locations and both may commit successfully. This is the intended conflict granularity: location-set overlap, not whole-domain serialization. An adapter may use coarser locking internally, but its externally observable semantics should preserve independent progress where supported.

Regression coverage: `TestAtomicHostTransactionsWithOverlappingLocationsRejectStaleCommit` begins two transactions against the same location and verifies first-writer-wins with stale-commit rejection. `TestAtomicHostTransactionsWithDisjointLocationsCanBothCommit` begins transactions against separate locations and verifies both commits succeed without a false conflict. These tests exercise a deterministic version-aware fake coordinator, not production adapter scheduling or race behavior.


## 30. Session-level multi-location transaction execution

The public Host ByRef invocation path now consumes the optional transaction capability end to end:

1. It resolves argument binding and canonical ByRef aliases, then snapshots every participating transaction descriptor before Host value reads.
2. If any non-Missing ByRef argument participates in a transaction, every non-Missing ByRef argument in that invocation must provide a compatible descriptor. Coordinator identity and transaction domain must match across the complete invocation.
3. It deterministically deduplicates aliases and sorts the unique location identities before calling one coordinator `Begin`.
4. Scalar values are read through the transaction snapshot. Array values and declaration metadata are read together through the optional array transaction capability.
5. VBA executes against invocation-local staged cells. On successful execution, all modified scalar and array states are staged through the same transaction and one Commit publishes the batch.
6. On execution or staging failure, the active transaction is rolled back and closed. A returned Commit error is terminal and is not followed by Rollback; a Commit panic is reported as an unknown outcome and is not retried. Close is attempted exactly once.

The interpreter does not combine a transaction-enabled invocation with independent per-location leases, versioned CAS, or compensation writes. The coordinator owns the complete isolation and atomicity boundary. The legacy path remains available for invocations that do not negotiate transaction support.

External adapter coverage is in `host_argument_transaction_external_conformance_test.go`: a public-package adapter is exercised through Session success and VBA runtime-error paths; direct coordinator tests cover read-your-writes, successful multi-location Commit, and stale-snapshot rejection. Failure injection additionally verifies that a returned Commit error is terminal and preserved without Rollback, Close errors do not undo committed writes, and a Commit panic reports an unknown outcome without retrying or rolling back. The public Session suite also exercises a mixed scalar-plus-array invocation: scalar values and array value/declaration metadata are staged in one coordinator transaction and become visible under one Commit. It also rejects a mixed transaction when the array snapshot changes after Begin, proving that the already-staged scalar is not partially published. A repeated public ByRef reference with a stable identity is passed twice to one procedure to verify alias deduplication and one version increment. Internal interpreter tests additionally cover mixed scalar/array atomicity, alias deduplication, overlapping/disjoint transactions, and lifecycle/error behavior.

This integration is implemented in source, but local Go compilation, targeted test execution, race detection, and full-suite verification remain pending until a functioning Go 1.23 runner provides usable logs. Do not treat committed test source as evidence that the suite passed.


## 31. Context cancellation before Commit

The external adapter conformance suite includes a deterministic cancellation case at the final pre-Commit phase. The test adapter stages a value, cancels the invocation context, and returns the context error from Stage. The Session must treat this as a pre-Commit failure: discard all staged writes with Rollback, then Close exactly once. Rollback must use a cancellation-detached context so cleanup can still execute after the caller cancels. The test asserts that Host values and version tokens remain unchanged and that Commit is never called.

This test is committed but remains unverified until a functioning Go 1.23 CI/local run is available. Cancellation observed by Commit is a separate boundary: after Commit has been attempted, the runtime must follow the adapter's terminal Commit contract and must not issue Rollback or retry an unknown outcome.

---



## 32. Cancellation during terminal Commit

Commit is a terminal operation. The runtime marks the transaction as CommitAttempted before calling the adapter. Once that callback begins, the runtime must not call Rollback and must not automatically retry Commit, even if the callback returns an error or panics. Close is still attempted exactly once.

The adapter must make the outcome semantics explicit:

- A **definitive Commit error** means the adapter guarantees that no staged location was published. The caller may safely report a failed transaction, but must not reuse the terminal transaction handle.
- An **unknown Commit outcome** means the adapter cannot determine whether its publication boundary was crossed (for example, a process/transport failure after sending the commit request). The runtime must preserve this uncertainty, must not Rollback, and must not retry. The embedding application may need reconciliation against durable Host state.
- A panic from Commit is treated as an unknown outcome unless the adapter can prove otherwise. Cancellation observed during Commit is not itself proof that publication did not occur; the adapter must report the actual outcome class.

The external conformance test for cancellation during Commit uses a deterministic adapter that cancels and returns a definitive pre-publication error. It verifies one Commit attempt, no Rollback, one Close, and unchanged Host values/version. The test is committed but not yet verified on a functioning Go 1.23 runner.

---



## 33. Adapter callback panics and error identity

Panics from transaction callbacks are converted into invocation errors so that the transaction scope can still attempt the remaining cleanup operations. If the panic payload is an `error`, its identity is preserved and can be recovered with `errors.Is` / `errors.As`. Non-error panic payloads remain available in the diagnostic text.

Commit is special: a Commit panic is reported as an unknown outcome. The runtime must not call Rollback or retry Commit after that terminal callback begins. Rollback and Close panics are reported independently and joined with the primary invocation error; a Rollback panic must not prevent the one permitted Close attempt.

The conformance suite covers Read + Rollback + Close panics and Stage panic. Array StageArray panic and partial-Begin cleanup panic coverage remain planned.

---



## 34. Array callback panic and partial Begin cleanup

The array transaction capability is subject to the same panic containment and cleanup guarantees as scalar callbacks. A panic from ReadArray or StageArray becomes an invocation error; an error-valued panic payload retains its identity through `errors.Is` / `errors.As`. In a mixed scalar/array invocation, failure during array staging must not publish earlier scalar stages, array values, or array declaration metadata.

Begin may return both a transaction handle and an error when resource acquisition was only partially completed. In that case the runtime does not call Rollback, because the transaction never entered the active state; it attempts Close exactly once. If Close also panics, the final error retains both the original Begin error and the cleanup panic.

External Session conformance coverage now includes ReadArray panic, StageArray panic with mixed scalar/array staged state, and partial Begin + Close panic. These tests are committed but must not be considered passed until a functioning Go 1.23 CI/local run completes.

---



## 35. Array transaction copy isolation and partial Begin errors

Array transaction implementations must detach mutable data at both boundaries. A ReadArray result must not expose the transaction's internal snapshot. StageArray must take ownership of a cloned value and cloned metadata before returning; later mutation by the caller must not alter the staged overlay. This includes array bounds and element-default metadata.

When Begin returns a partial transaction handle and an error, Close is the only cleanup callback. A returned Close error is joined with the Begin error and must preserve both error identities. Rollback is not called because Begin did not establish an active transaction.

The external conformance suite now tests both returned Close errors and Close panics for partial Begin, as well as ReadArray/StageArray clone isolation. These tests still require execution on a functioning Go toolchain.

---



## 36. Cancellation semantics for array transaction callbacks

The invocation context is passed to ReadArray and StageArray. An adapter should check `ctx.Err()` before beginning expensive work and before accepting staged data. If cancellation occurs during either operation, it should return the context error and leave the transaction overlay unchanged for that operation. The interpreter then rolls back the still-active transaction and closes it using its cleanup path.

The external conformance suite cancels the invocation context from inside each array callback. It verifies that `context.Canceled` remains discoverable, no mixed scalar/array values or versions are published, and Rollback and Close each occur exactly once. Cleanup must remain possible after cancellation; the interpreter uses a cancellation-independent context for Rollback.

---



## 37. Mixed scalar/array failure aggregation

A mixed ByRef invocation stages scalar and array writes under one transaction. If scalar staging succeeds but StageArray fails, the transaction must remain unpublished and enter the rollback/close cleanup path. Errors from the primary StageArray failure, Rollback, and Close are all independently observable; implementations should aggregate them without replacing the primary failure. The conformance test checks each identity with `errors.Is`, verifies both storage values and versions remain unchanged, and asserts exactly one Begin, no Commit, one Rollback, and one Close.

---



## 21. Array ByRef alias deduplication at the coordinator boundary

Array references may opt into alias deduplication by implementing `HostArrayArgumentReferenceIdentity`. Equal non-empty `ArgumentReferenceIdentity` and `ArrayStorageIdentity` values identify interchangeable wrappers for one array storage location. In a coordinator transaction, the canonical location is read and staged once while all aliased VBA parameters share the same array value/metadata overlay. The external conformance regression `TestExternalSessionDeduplicatesAliasedArrayByRefLocation` asserts one Begin, one ReadArray, one StageArray, one Commit, one Close, shared sequential element updates, and one version increment.


## 22. Distinct wrappers and stable array identity

Alias identity is a storage contract, not a Go object identity. Two independently allocated Go wrapper values may represent the same Host array. If both implement `HostArrayArgumentReferenceIdentity`, their non-empty `ArgumentReferenceIdentity` and `ArrayStorageIdentity` values must match the canonical Host location identity and both wrappers must be interchangeable views of the same storage. The Session transaction path deduplicates the location and shares one array snapshot/overlay. Regression: `TestExternalSessionDeduplicatesDistinctArrayWrappersWithSameIdentity`.


## 23. Reject invalid array alias identities before transaction negotiation

An array adapter that opts into `HostArrayArgumentReferenceIdentity` must return a non-empty `ArrayStorageIdentity` equal to its `ArgumentReferenceIdentity`. An empty or mismatched value is a preflight contract violation. GoVBA rejects it before coordinator Begin or any transaction Read/Stage callback; the adapter must not rely on a later storage callback to repair an inconsistent identity. Regression: `TestExternalSessionRejectsInvalidArrayStorageIdentityBeforeTransaction`.


## 24. Array identity callback failures and alias declaration validation

The optional `ArrayStorageIdentity` callback is adapter code and may panic. GoVBA samples it through a panic boundary and returns a structured Host capability error before transaction negotiation. An identity callback is sampled once per array argument during the invocation preflight. The shared metadata snapshot is then validated independently against every aliased VBA parameter declaration; a location that cannot satisfy all declarations (for example, one Long array passed as both `Long()` and `String()`) is rejected before Begin or any Host transaction callback. Regressions: `TestExternalSessionContainsArrayStorageIdentityPanicBeforeTransaction` and `TestExternalSessionRejectsAliasedArrayMetadataIncompatibleWithSecondDeclaration`.


Array alias validation also enforces declared rank: the same Host array storage location cannot satisfy conflicting rank-1 and rank-2 VBA parameter declarations. This is checked against the shared metadata snapshot before transaction Begin. The fallback path that samples ByRef identity when an invocation-wide snapshot is absent is panic-safe and uses the same capability error handling as the public invocation path. Regression: `TestExternalSessionRejectsAliasedArrayRankMismatchBeforeTransaction`.


Host transaction descriptors are sampled once per ByRef argument during invocation preflight. Adapter implementations should treat descriptor callbacks as read-only capability queries. A panic is converted to an invocation error before transaction Begin; no Host transaction callback or Host write is performed. The public Session regression `TestExternalSessionSamplesTransactionDescriptorOnceAndContainsPanic` covers both the successful one-commit path and the pre-Begin panic path.


When multiple ByRef arguments describe the same logical location, the interpreter deduplicates the location passed to Begin. The first argument in call order supplies the canonical opaque Handle; subsequent aliases use that canonical transaction location for reads and staging. Adapter implementations must therefore ensure all handles for a shared Identity refer to the same underlying storage location. Regression coverage: `TestExternalHostAdapterAliasedDescriptorsUseFirstArgumentOpaqueHandle`.


For UDT array parameters, matching `ElementTypeIdentity`, UDT name, and value identity is necessary but not sufficient. The Host-provided `ElementDefault` must also match the declared UDT field set and each field's Variant kind; field names are compared case-insensitively. Nested UDT fields are checked recursively. This catches incomplete or incompatible adapter defaults during preflight, before Host storage is read or a transaction begins.


The UDT field-shape check also follows array-valued fields through their declared element defaults. This includes nested UDT identity checks and Enum annotations carried by scalar Long-backed fields. Array bounds and allocated runtime contents are not inferred from the declaration default; this check validates the declared element contract only.


## 38. Durable outcome recovery and idempotency (design only)

The current API exposes terminal Commit semantics and the `ErrHostArgumentCommitOutcomeUnknown` sentinel, but it does not yet expose durable operation IDs or a status resolver. Do not claim that unknown outcomes can currently be resolved programmatically.

The next API revision is specified in [HOST_TRANSACTION_RECOVERY.md](HOST_TRANSACTION_RECOVERY.md). It requires a caller-stable OperationID, request fingerprint, durable coordinator operation record, typed Resolve result, and atomic coupling of the committed operation record with the full multi-location publication. A resolver is read-only with respect to business data and must never re-execute VBA.

This is intentionally a protocol/design milestone, not a production interface or implementation. Existing adapters remain source-compatible and continue to use the current terminal Commit contract.
