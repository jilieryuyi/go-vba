# Host transaction adapter conformance

This checklist defines the minimum behavioral contract for an adapter that
implements `runtime.HostArgumentTransactionCoordinator` and
`runtime.HostArgumentTransaction`. It is independent of VBA syntax and
interpreter fixtures: adapters are responsible for satisfying the contract at
the storage boundary.

## Required coordinator behavior

- `Identity` is stable, non-empty, side-effect-free, and safe for concurrent
  calls.
- `Begin` establishes one consistent snapshot for the complete location set,
  including values, array values, array declaration metadata, and version
  tokens.
- Transaction reads observe the Begin snapshot, not later live Host mutations.
- A returned transaction owns the snapshot and every resource needed through
  `Close`.
- If `Begin` returns both a transaction and an error, the caller closes the
  partial transaction exactly once and does not call Rollback.
- If `Begin` panics before returning a handle, the adapter cleans up resources
  it acquired internally.

## Required transaction behavior

| Scenario | Required result |
|---|---|
| Read | Reads from the transaction snapshot |
| Stage | Changes only private transaction staging; never publishes early |
| Commit success | Publishes all staged locations atomically |
| Commit conflict | Publishes none; wraps `ErrHostArgumentTransactionConflict` |
| Definite Commit failure | Publishes none |
| Unknown Commit outcome | Wraps `ErrHostArgumentCommitOutcomeUnknown`; callers must not blindly retry |
| Rollback success | Discards scalar, array, and array-metadata staging |
| Rollback failure/panic | Must not permit Commit; Close remains callable |
| Close failure/panic | Retains ownership and allows a later Close retry |
| Close after terminal operation | Releases resources without changing the established Commit/Rollback outcome |

## Array value and metadata

An array replacement is one logical write. The array value and
`ArrayArgumentMetadata` must describe the same snapshot and must be staged,
conflict-checked, committed, and rolled back together.

Before accepting a replacement, adapters should validate the pair using
`ArrayArgumentMetadata.ValidateValue`. In particular, rank, inclusive bounds,
element default/declaration shape, Enum/UDT identity, and object element
declaration identity must not diverge. A rejected StageArray must not leave
either half in private staging.

## Concurrency and native-host constraints

- Independent transactions may execute concurrently. Shared Host state and
  version validation/publication must be synchronized by the adapter.
- Validate every staged location under one publication lock/atomic Host
  operation before publishing any scalar or array replacement.
- A conflict in one location must not publish another location from the same
  transaction.
- Do not hold a global Host lock across VBA execution.
- For thread-affine APIs such as COM STA objects, dispatch every operation,
  including `Close`, to the owning apartment. A Go mutex does not provide
  thread affinity.
- Treat location handles as opaque and valid through successful Close.


## Recoverable operation reservation

A coordinator implementing `HostArgumentOperationCoordinator` must maintain a
durable operation ledger keyed by `OperationID` and bind each key to exactly
one immutable `Fingerprint`. Reservation must be atomic with respect to
concurrent callers.

| Existing operation record | Same fingerprint | Different fingerprint |
|---|---|---|
| No record | Reserve one execution owner | Not applicable |
| Reserved / executing | Reject as in-progress; do not create another owner | Reject as fingerprint mismatch |
| Completed | Reject re-execution; status lookup reports completion but does not itself return the invocation result | Reject as fingerprint mismatch |
| Outcome unknown | Do not execute again; require reconciliation | Reject as fingerprint mismatch |

A successful Rollback marks the reservation as aborted and may release the
execution claim so the same OperationID and fingerprint can be attempted again.
This is safe only when the adapter can prove that Rollback discarded all
staged writes and that no non-transactional side effects escaped. A failed or
panicking Rollback must not be treated as aborted; it remains unresolved and
must not silently grant a second execution owner.


### Read-only operation status lookup

The public adapter contract separates reconciliation from observation:
`HostArgumentTransactionRecovery.ResolveHostArgumentTransaction` may advance
a durable CommitDecided operation, while
`HostArgumentTransactionStatusLookup.LookupHostArgumentTransaction` is
strictly read-only and must never publish data or transition registry state.
Runtime's `HostArgumentOperationRecoveryCoordinator.LookupOperation` bridge
must use only the latter capability; it must never call the mutating resolver.

The reusable `HostArgumentTransactionRegistryStatusLookup` adapter wraps any
`HostArgumentTransactionOperationRegistry` and implements the read-only
capability through its `Get` method. `Get` must remain observational and must
not reconcile or transition records. The in-memory registry is process-local
and is not crash-durable; production recovery requires a durable registry.

Adapters may additionally implement `HostArgumentOperationRecoveryCoordinator`. Its lookup accepts a typed `HostArgumentOperationLookup` containing Domain, OperationID, and Fingerprint.
Its `LookupOperation` capability is read-only: it must not create a reservation,
start execution, or change an operation's state. It returns `reserved`, `commit-decided`, `completed`, `aborted`, or
`outcome-unknown`, scoped by domain,
OperationID, and the exact Fingerprint. The public recovery bridge maps Prepared to `reserved`, CommitDecided to
`commit-decided`, Committed to `completed`, Aborted to `aborted`, and Unknown
to `outcome-unknown`. Preserving CommitDecided separately is important because
a durable commit decision is irreversible and must never be reconciled as
Aborted. A wrong fingerprint wraps `ErrHostArgumentOperationFingerprintMismatch`;
an unknown ID or domain wraps `ErrHostArgumentOperationNotFound`. A cancelled lookup returns the context error.

Status lookup is deliberately separate from both reconciliation and result replay. A completed status
proves only that the adapter's durable ledger recorded completion; it does not
supply the original VBA return value or ByRef output values. Do not replay a
partial result. A future result capability must atomically persist and return
the complete observable invocation result, including ByRef outputs, and must
define serialization/version compatibility.

The current `BeginOperation` method returns only a transaction handle and an
error. It is sufficient to prevent a duplicate execution owner when the
adapter reports non-owner states as errors, but it does not itself return a
previous completed result or provide a query/reconciliation API. Production
adapters that need transparent result replay should expose a separate durable
operation-status/result capability before GoVBA adds a result-bearing API.
Do not infer "not executed" from a timeout, transport failure, or missing
response.

The reference tests in
`internal/runtime/host_argument_transaction_contract_test.go` model atomic
reservation, same-ID fingerprint mismatch, concurrent duplicate rejection,
completed-operation rejection, and unknown-outcome rejection. These are
contract examples, not evidence that an external adapter has durable storage.

## Repository reference contract tests

`internal/runtime/host_argument_transaction_contract_test.go` contains a
reference coordinator and tests for:

- all-or-nothing publication across multiple scalar locations;
- optimistic conflict detection without partial writes;
- Rollback clearing scalar, array, and metadata staging;
- atomic array value + declaration metadata publication;
- array conflict preserving a concurrent value/metadata pair;
- rejecting mismatched array bounds before staging;
- Begin-snapshot reads after a concurrent Host update;
- concurrent Commit attempts with exactly one winner;
- mixed scalar + array transaction conflict with no partial scalar publication.

These tests validate the reference contract model. They do not certify a
separate production adapter; each real adapter must run equivalent scenarios
against its own storage implementation.

## Validation

The repository CI workflow runs gofmt, `go test ./...`, race detection on
Linux, `go vet ./...`, and Windows native Automation tests. A commit is not
considered verified until the workflow has completed and its logs are
inspectable.
