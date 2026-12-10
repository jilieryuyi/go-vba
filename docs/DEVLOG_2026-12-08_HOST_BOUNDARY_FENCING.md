# Host-boundary fencing requirement for commit-decision recovery

Date: 2026-12-08

## Review finding

The first lease-aware commit-recovery implementation fenced registry transitions but accepted the legacy publisher signature, which did not receive the lease ownership token or fencing epoch. A registry check cannot prevent a stale publisher from performing an external Host write before its later registry transition is rejected.

## Correction

- Introduced `HostArgumentTransactionFencedRecoveryPublishFunc`, passing the operation request, unforgeable lease ownership token, and fencing epoch to the Host publisher.
- `RecoverCommitDecisionWithLease` now requires the lease store to implement both active-lease validation and durable epoch high-water lookup.
- Before invoking the Host callback, the coordinator validates the active token/epoch, checks the lease-store high-water mark, and publishes the same epoch to the fenced operation registry.
- The callback contract explicitly requires atomic enforcement of token and epoch at the actual Host mutation boundary, as well as idempotency by stable OperationID.
- Updated success and handoff tests. The cross-handle stale-owner test now verifies that the delayed owner's Host write is rejected by active-lease validation after owner 2 takes epoch 2.

## Safety boundary

Preflight validation by GoVBA is not a substitute for Host-side enforcement: ownership can change between a preflight check and a Host mutation. The Host adapter must check the fencing token/epoch as part of the mutation's own serialization or transaction boundary. Registry fencing then independently prevents stale state publication.

## Validation

Changes are committed, but formatting and test execution remain unverified while GitHub Actions jobs fail before runner allocation.

## Stronger handoff race coverage

The WAL handoff regression now resumes owner 1 while owner 2 is still blocked inside its Host publisher and still owns the active epoch-2 lease. It asserts owner 1's token is rejected while the successor marker is present, that owner 1 cannot remove or invalidate the successor's marker, and that owner 2 can then finish the durable commit. This is stronger than checking stale rejection only after the successor has already completed and released its lease.

## Lease token propagation correction (2026-12-10)

A follow-up end-to-end API audit found that the mutation-batch fenced adapter received only the monotonic epoch. Although the lease token was validated by GoVBA before recovery, that check was a preflight operation and could not by itself close the validation-to-write race.

The strict lease-backed path now requires `HostArgumentTransactionLeaseFencedMutationAdapter`. Its `ApplyMutationWithLease` receives both the opaque ownership token and fencing epoch. The Host implementation must validate the token as the current owner, reject lower epochs, and perform compare-and-apply in the same Host transaction. The older epoch-only interface remains available for non-lease integrations, but it no longer satisfies the lease-backed batch coordinator constructor.

The lease-bound adapter now carries the token and epoch from the acquired lease through to the Host mutation call. The regression fake models token binding as well as epoch monotonicity, and a new test verifies that a former owner's token is rejected even when it presents the current epoch.

This closes a contract omission in the GoVBA API. It does not implement the Host's storage transaction: every real Office/Host adapter must implement the new strict interface using its own atomic transaction, compare-and-swap, or equivalent serialized mutation boundary.

Commits:
- `cba3d14`: define strict token-plus-epoch Host interface.
- `e4d925c`: require it in lease-backed batch recovery and propagate lease token.
- `754dea7`: extend test Host with token binding.
- `65bf6f2`: add same-epoch wrong-token rejection coverage.

Validation remains pending because GitHub Actions job logs are unavailable; compile, race, and Windows-native execution have not been confirmed.


## CommitDecided staged-payload recovery fencing (2026-12-10)

Added `RecoverStagedHostArgumentTransactionCommitWithLease` as the strict
crash-recovery entry point. It audits the immutable manifest and Applied
receipts, loads the staged payload, acquires a cross-process recovery lease,
publishes the lease epoch into the operation registry, and invokes the Host
publisher with both ownership token and epoch. The existing lease recovery
coordinator wraps registry transitions with
`CompareAndTransitionWithFencingEpoch`, preventing an old worker from
publishing a terminal registry state under a stale epoch.

Regression coverage verifies that the Host publisher receives a non-empty
token and positive epoch, can validate the active lease, observes the epoch
already durably published before publication, and that the lease is released
after success or publication failure. A failed publication leaves the
operation in Unknown with its durable commit decision, allowing idempotent
recovery rather than replaying VBA or reapplying individual mutations.

The original `RecoverStagedHostArgumentTransactionCommit` remains for
compatibility, but it is not the strict cross-process fenced path. Real Host
adapters must enforce token + epoch atomically with payload publication and
return the same durable result token for retries of one OperationID.

Validation: source and tests committed; GitHub Actions results are pending.

The staged-commit regression also retries the already Committed operation and
asserts that the publisher is not called again and the lease epoch remains
unchanged. This preserves the terminal fast path as read-only and prevents
unnecessary lease churn or duplicate Host publication.


## Durable Host publication lookup (2026-12-10)

Added `RecoverStagedHostArgumentTransactionCommitWithLeaseAndLookup`.
After the recovery lease is acquired and its epoch is persisted in the
operation registry, the coordinator queries the Host's authoritative durable
publication record using the stable operation request identity. A proven
existing publication supplies the durable result token and skips publication;
a not-found result falls through to the existing token + epoch fenced publisher.

The lookup contract is strict: found requires a non-empty stable result token;
not-found requires an empty token. Inconsistent results fail closed and leave
the operation Unknown with its durable CommitDecided evidence. This covers the
important crash window where Host committed but the acknowledgement or local
Committed transition was lost. It does not eliminate the need for publisher
idempotency in the lookup-to-publish crash window.

Tests cover found (no duplicate publish), not-found (publish once), and
inconsistent lookup output (reject without publishing). CI status remains
unverified until logs are available.


## Typed Host publication receipt (2026-12-10)

Added a versioned durable receipt contract binding the Host commit to
DomainIdentity, OperationID, request fingerprint, SHA-256 of the exact staged
payload, committed state, and stable ResultToken. The constructor produces
the canonical receipt; validation recomputes the staged payload digest and
rejects identity or payload mismatches.

Added the strongly typed recovery entry point
`RecoverStagedHostArgumentTransactionCommitWithLeaseAndReceipt`. It accepts
an existing Host commit only when the receipt matches the exact payload.
Tests cover successful receipt reconciliation, payload tampering, and
operation identity mismatch. The older tuple lookup remains available for
compatibility; the typed receipt API is preferred for new Host adapters.


## Atomic Host publish-or-load boundary (2026-12-10)

Added `HostArgumentTransactionStagedPayloadAtomicPublisher` and
`RecoverStagedHostArgumentTransactionCommitWithAtomicPublisher`. This
combines durable receipt lookup and create-if-absent publication in one Host
operation. Existing receipts are returned without replaying effects; absent
receipts require current owner token + fencing epoch validation and atomic
business-write/receipt creation.

Added a concurrent 16-caller test double test asserting one receipt creation,
plus a recovery integration test. The test double demonstrates the contract
shape but is not evidence of a real Host adapter's transactional guarantees.
Those guarantees must be implemented using the Host's durable transaction or
uniqueness mechanism. CI remains unverified due unavailable logs.
