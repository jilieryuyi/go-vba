# Host Transaction Recovery and Idempotency Protocol

Status: partial API foundation and a single-process file-backed registry are implemented; **crash-safe Host publication recovery is not implemented and is not a current GoVBA API guarantee.**

## 1. Why a second Commit call is not recovery

The current transaction contract deliberately treats Commit as a terminal attempt. A returned definitive error means no publication; `ErrHostArgumentCommitOutcomeUnknown` or a Commit panic means publication may have occurred. Reusing the same transaction handle, calling Rollback after Commit, or blindly invoking the VBA procedure again is unsafe.

A recovery protocol must answer a different question:

> What happened to this exact logical invocation at the Host's durable publication boundary?

It must not re-execute VBA to discover the answer.

## 2. Stable operation identity

Introduce a caller-supplied `OperationID` for the outermost Host ByRef invocation. It must be generated before the first attempt and reused unchanged for every retry/reconciliation attempt belonging to the same logical user operation.

Requirements:

- Non-empty, high-entropy, globally unique within the adapter's documented retention scope.
- Stable across process restarts and transport retries.
- Never generated inside the coordinator's `Begin` method; doing so would create a new identity on every retry.
- Bound to the coordinator identity and transaction domain.
- Associated with a canonical request fingerprint. The fingerprint covers the sorted unique location identities, operation kind/schema version, and adapter-defined request metadata. It must not hash mutable opaque pointer addresses.
- Reuse of an OperationID with a different fingerprint is a hard idempotency-key-reuse error; it must never silently attach to another transaction.

The initial API should require explicit operation identity for callers who opt into recoverable commits. Existing transactions remain unchanged and retain their current semantics.

## 3. Durable coordinator record

Before accepting staged writes, the adapter must durably register the operation identity and fingerprint. A coordinator record has one of these states:

| State | Meaning | Recovery interpretation |
|---|---|---|
| Prepared | Identity/fingerprint reserved; no publication | Not committed; transaction may be resumed or safely abandoned according to adapter policy |
| CommitDecided | Durable decision and complete staged payload exist | Must complete publication or report pending; never start a second logical operation |
| Committed | All locations published atomically | Return the original committed result |
| Aborted | Definitive no-publication decision | Safe to report not committed |
| Unknown | Adapter cannot prove any of the above | Caller must continue reconciliation; no automatic re-execution |

Before recording CommitDecided, the adapter must durably persist the complete staged write set (including array declaration metadata) and its fingerprint. The adapter's recovery worker must be able to finish publication from that durable payload without rerunning VBA or relying on the lost client process. The storage engine must atomically couple the Commit decision, all location writes, and the durable Committed record. If the backend cannot do that, it cannot advertise durable outcome recovery. Writing a status record before or after an unrelated multi-location update is insufficient because a crash between the two creates a false answer.

## 4. Resolve, do not retry

The proposed coordinator capability is conceptually:

```go
type HostArgumentTransactionRecovery interface {
    ResolveHostArgumentTransaction(
        ctx context.Context,
        domainIdentity string,
        operationID HostArgumentTransactionOperationID,
        requestFingerprint string,
    ) (HostArgumentTransactionResolution, error)
}
```

The result is a typed state, not a bool:

```go
type HostArgumentTransactionResolution struct {
    State       HostArgumentTransactionResolutionState
    OperationID HostArgumentTransactionOperationID
    Fingerprint string
    ResultToken string // opaque, optional, adapter-owned
}
```

Resolution must be read-only with respect to business data. It may advance internal recovery of an already durable CommitDecided operation, but it must never re-run VBA or apply a second independent write set.

The resolver must validate the fingerprint. A mismatch returns a dedicated error and no state from the conflicting request.

## 5. Idempotent Begin and Commit

A recovery-capable Begin receives the same OperationID and fingerprint:

- First Begin reserves the ID and returns a transaction bound to it.
- Repeated Begin for the same ID/fingerprint attaches to or reports the existing operation; it does not allocate a second logical operation.
- Repeated Begin with a different fingerprint fails.
- Commit for an already Committed operation returns the original committed result.
- Commit for an Aborted operation remains aborted.
- Commit for CommitDecided may finish the existing publication decision, but must not create a second one.
- A terminal transaction object is still terminal. Idempotency is implemented by the coordinator's durable operation registry, not by reusing a closed transaction handle.

The adapter must document whether concurrent callers using the same OperationID block, receive Pending, or receive a retryable in-progress response. They must never both publish.

## 6. Crash-point matrix

A conforming adapter must inject a crash/fault at each boundary and prove that Resolve returns a truthful state after restart:

1. Before operation registration.
2. After Prepared is durable, before any staged data is accepted.
3. After staging, before CommitDecided.
4. After CommitDecided, before publishing any location.
5. During the atomic publication boundary.
6. After publication, before the Committed record becomes visible (these must be one atomic backend transaction).
7. After Committed is durable, before the client receives the response.
8. During Close after successful Commit.

Expected rules:

- Before CommitDecided, recovery may prove Aborted/not committed.
- After CommitDecided, the complete staged payload is already durable; recovery must complete or report Pending/Unknown; it cannot report Aborted merely because the response was lost.
- The all-location publication and Committed record must share one atomic durability boundary.
- Close failure never changes Committed to Aborted.
- If the backend cannot atomically couple data and operation record, Resolve must report Unknown rather than manufacture certainty.

## 7. Retention and key reuse

Operation records must be retained longer than the maximum supported client retry/reconciliation window. Expiring a record while a client may still retry reopens duplicate-publication risk.

After expiry, the adapter must not silently treat an old OperationID as new unless it can prove the caller's retry window has ended. Safer options are permanent compact tombstones or a documented bounded idempotency window with explicit expired-key errors.

## 8. VBA execution boundary

A crucial constraint: the interpreter cannot safely rerun the VBA procedure after an unknown Commit. VBA may have invoked external COM methods, written files, sent messages, or changed non-transactional state before Commit. Even if Host storage is idempotent, those effects may not be.

Therefore:

- OperationID identifies one execution attempt's Host transaction, not permission to re-execute arbitrary VBA.
- Recovery after unknown Commit is a coordinator status query only.
- A new VBA execution requires a new user/business operation decision and a new OperationID.
- If a future API offers automatic procedure replay, it must require a separately declared replay-safe procedure contract and must account for every external side effect. It is out of scope here.

## 9. Required conformance tests before implementation is enabled

- Same OperationID + same fingerprint resolves to one logical operation.
- Same OperationID + different fingerprint is rejected.
- Concurrent duplicate Begin cannot create two publication candidates.
- Commit response lost after durable publication resolves to Committed.
- CommitDecided recovery finishes the same operation exactly once.
- Pre-decision crash resolves to Aborted/not committed.
- Close failure after Committed continues to resolve Committed.
- Operation record and all Host locations are atomic across crash injection.
- Expired/unknown IDs never silently become fresh operations inside the supported retry window.
- Resolve never invokes VBA, Stage, or a second business write.
- Resolution errors preserve transport cancellation separately from the durable state result.

Until these tests pass against a durable adapter implementation, the current `ErrHostArgumentCommitOutcomeUnknown` remains an instruction to reconcile manually; it is not automatically recoverable by GoVBA.


## 10. Implemented foundation: canonical request fingerprint helper

GoVBA now provides `ComputeHostArgumentTransactionFingerprint` in the root package, together with `HostArgumentTransactionFingerprintInput`.

The helper:
- Requires coordinator identity, transaction domain, operation kind, and at least one valid opaque location.
- Trims and sorts location identities, and deduplicates aliases. Reordering ByRef arguments or using another wrapper for the same canonical location therefore does not change the result.
- Uses length-prefixed fields and SHA-256 with a versioned domain separator, avoiding ambiguous concatenation.
- Includes caller-supplied canonical adapter metadata, but deliberately excludes opaque handles, mutable Host values, and OperationID.
- Returns a lowercase 64-character hex digest.

The helper does **not** create or persist an OperationID, register an operation, make Begin/Commit idempotent, or resolve unknown outcomes. Adapters must still bind an externally stable OperationID to the returned fingerprint in durable storage. Metadata canonicalization remains the adapter's responsibility.

Regression tests cover order/alias invariance, changes to coordinator/domain/operation kind/metadata, and invalid inputs. They are committed but have not yet been executed by a functioning Go runner.


## 11. Public recovery capability types (implemented foundation)

GoVBA now defines these public root-package types in `host_argument_transaction_recovery.go`:

- `HostArgumentTransactionOperationID` and `NewHostArgumentTransactionOperationID`: a caller-supplied stable ID. The constructor trims surrounding whitespace and rejects an empty value; it deliberately does not generate IDs.
- `HostArgumentTransactionResolutionState`: typed Prepared, CommitDecided, Committed, Aborted, and Unknown states.
- `HostArgumentTransactionResolution`: returns the operation ID, request fingerprint, state, and optional opaque result token.
- `HostArgumentTransactionRecovery`: optional adapter capability with a context-aware Resolve method.
- `ValidateHostArgumentTransactionRecoveryRequest`: validates domain, operation ID, and the lowercase 64-character SHA-256 fingerprint format before resolution.

These types do not change the existing `HostArgumentTransactionCoordinator` interface. Existing adapters remain source-compatible and may opt in by implementing the optional recovery interface. GoVBA does not yet wire this capability into `Session.InvokePublicProcedureWithHostArguments`, does not persist operation records, and does not implement idempotent Begin/Commit. Those require a separate explicit invocation API and a durable adapter registry.

The validation helper checks fingerprint syntax, not whether the adapter has bound that fingerprint to the supplied operation ID. That binding is the resolver's mandatory responsibility; mismatch must return `ErrHostArgumentTransactionFingerprintMismatch` and no conflicting transaction state.


## 12. Operation registry API and process-local reference implementation

The public API now includes `HostArgumentTransactionOperationRegistry`:

- `Reserve(domain, operationID, fingerprint)` atomically creates a Prepared record or returns the existing record for the same binding. Its `created` result is true for exactly one concurrent caller.
- Reusing the same domain/ID with a different fingerprint returns `ErrHostArgumentTransactionFingerprintMismatch` and does not reveal the existing record.
- `Get` returns a point-in-time record only for the exact ID/fingerprint binding.
- `CompareAndTransition` performs a state compare-and-swap. Concurrent callers using the same expected state cannot both advance it; stale callers receive `ErrHostArgumentTransactionStateConflict`.

The allowed state graph is deliberately restrictive:

- Prepared -> CommitDecided or Unknown.
- CommitDecided -> Committed or Unknown.
- Unknown -> Committed, or -> Aborted only through the evidence-bearing resolver after the adapter has obtained proof from its authoritative storage boundary.
- No ordinary CAS transition may enter Aborted; even Prepared -> Aborted requires an explicit, durable audit-evidence contract.
- Committed and Aborted are terminal. Repeating the same state is idempotent.

`MemoryHostArgumentTransactionOperationRegistry` is provided as a mutex-protected process-local implementation and test reference. It loses all records on process exit. It does not provide crash recovery, durable idempotency, exactly-once publication, or atomicity between records and Host data. Production adapters must provide a durable implementation whose storage transaction couples state changes with Host publication; they must not use the memory implementation to claim recovery guarantees.

The registry is a primitive, not yet connected to the existing invocation pipeline. It does not create Host transactions, stage data, commit writes, or rerun VBA.


## 13. Registry-backed read-only resolver (implemented foundation)

`HostArgumentTransactionRegistryResolver` adapts a `HostArgumentTransactionOperationRegistry` to `HostArgumentTransactionRecovery`. Its Resolve method validates through the registry's exact ID/fingerprint lookup and propagates context cancellation. It does not invoke VBA, begin a Host transaction, stage values, commit, or replay writes.

This is a composition utility, not a durable implementation. With `MemoryHostArgumentTransactionOperationRegistry`, it can resolve only while the process and in-memory records remain alive. A production adapter must supply a durable registry and separately implement the atomic publication protocol described above. The resolver is not automatically installed on existing coordinators or Sessions.


## 14. Validated operation request envelope (implemented foundation)

`HostArgumentTransactionOperationRequest` packages the caller-supplied OperationID with the coordinator/domain/operation kind, declared locations, adapter-canonical metadata, and computed fingerprint.

- `NewHostArgumentTransactionOperationRequest` computes the fingerprint using the existing canonical helper and validates the ID/domain binding format.
- `Validate` recomputes the fingerprint before use. If callers mutate the exported metadata or location list after construction, the request is rejected rather than silently using a stale fingerprint.
- `Reserve` delegates the exact domain/ID/fingerprint tuple to an operation registry and returns its `created` result. Repeated reservations converge on the existing record.
- `Resolve` delegates to a recovery capability and remains read-only with respect to VBA execution and Host business data.

The request envelope does not execute a procedure and is not a substitute for an idempotent coordinator Begin. The caller must ensure metadata is canonical and must reuse the same OperationID only for the same logical operation. The exported slices mean the value is immutable by convention; validation detects content changes before Reserve/Resolve.


## 15. Optional idempotent coordinator Begin contract (implemented API)

GoVBA now exposes an opt-in `HostArgumentTransactionIdempotentCoordinator` extension without changing the legacy `HostArgumentTransactionCoordinator` interface. Its `BeginHostArgumentTransaction` receives the caller's stable OperationID and the canonical request fingerprint together with the domain and location set.

The response is a `HostArgumentTransactionBeginResult`:

- Prepared or CommitDecided must return a transaction handle attached to that exact operation.
- Committed or Aborted must return no transaction handle and the original terminal resolution.
- Unknown must return no transaction handle. The caller must Resolve/reconcile; it must not interpret Unknown as permission to execute VBA again.
- The returned resolution must echo the exact OperationID and fingerprint.

`HostArgumentTransactionOperationRequest.Begin` validates the request, checks the coordinator identity, normalizes nil context, invokes only the optional idempotent method, and validates the response shape. It deliberately never falls back to legacy `Begin`, because silently dropping the idempotency key would invalidate retry safety.

This is an adapter-facing API contract and request-level helper only. The existing Session invocation path still calls the legacy coordinator Begin. The optional interface is not yet connected to interpreter transaction scope or a new Session invocation method. Production adapters must implement durable atomic reservation/publication themselves; the in-memory registry remains unsuitable for crash recovery.

## 16. Versioned record codec and file-backed registry (implemented partial backend)

The root package now includes HostArgumentTransactionRegistryRecord and strict version-1 JSON encoding/decoding. Records bind a domain identity to the exact OperationID/fingerprint and resolution metadata. Validation rejects inconsistent state/decision/evidence combinations, unsupported record versions, unknown fields, and trailing JSON.

FileHostArgumentTransactionOperationRegistry provides a standard-library-only single-file snapshot backend. It writes a same-directory temporary file, syncs it, closes it, atomically renames it over the snapshot, and syncs the parent directory on non-Windows platforms. It restores and validates records at open time and persists evidence-backed abort state in the same snapshot as the terminal state.

Important scope limits:

- Multiple registry instances for the same canonical path in one process share a path lock and reload the latest snapshot before each operation. Cross-process locking/CAS is not implemented; do not let separate processes write the same file.
- Windows currently syncs the temporary file but skips parent-directory sync; crash-durability semantics require platform-specific validation.
- The backend persists the registry snapshot only. It cannot atomically couple the record update with arbitrary external Host storage publication.
- Therefore this backend is useful for local durable registry state and tests, but it does not by itself make the VBA invocation pipeline crash-safe or provide exactly-once Host publication.

The file backend and codec are not automatically wired into Session invocation. A production Office adapter still needs a backend transaction/WAL that couples the Commit decision, all Host location writes, and the Committed record under one durability boundary.


## 17. Append-only registry WAL journal (implemented primitive)

`HostArgumentTransactionRegistryWAL` adds a standard-library-only append journal for validated registry records:

- Each frame contains a length-prefixed JSON event, a monotonically increasing sequence number, a schema version, and an IEEE CRC-32 checksum.
- Every append validates the versioned registry record, writes the complete frame, and calls file Sync before reporting success.
- Recovery replays complete frames in sequence order. An incomplete final header or payload is treated as a torn tail and truncated to the last complete frame; a complete frame with a bad checksum, invalid length, unsupported event version, invalid record, or sequence gap is rejected as corruption.
- Unknown JSON fields and trailing JSON values are rejected. A failed write or Sync poisons the live WAL instance because the append's durability is uncertain; close and reopen to reconcile the on-disk result.
- Same-process instances share the path lock and refresh the journal before append/read. Cross-process locking is not implemented.

This is an append-only journal primitive, not yet a replacement for FileHostArgumentTransactionOperationRegistry and not yet wired into Session or Host publication. It currently exposes validated entries for an adapter to replay; it does not itself enforce the complete operation state machine across successive entries, compact the journal, or atomically couple registry events with external Office Host writes. Do not claim exactly-once publication from this component alone.


### WAL state-history validation

The WAL now validates the history across complete-record events, not just each record in isolation. For each `(DomainIdentity, OperationID)` key, the first event must be Prepared; later events must follow the recovery state graph. Fingerprints cannot change, commit-decision markers cannot regress, result tokens cannot be replaced, and abort evidence cannot be followed by another event. The same validator runs before append and after replay, so a caller cannot append an individually valid but historically impossible record, and a checksum-valid but semantically impossible journal is rejected during recovery.
