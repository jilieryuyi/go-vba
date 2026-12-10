# StageArray recursive rollback and transaction integration plan — 2026-12-10

## Context

The nested UDT/object-array StageArray fixture now covers the graph:

`Array -> OuterRecord -> InnerRecord -> Reference` plus `InnerRecord.References[0]`.

The source array and `HostArrayArgumentMetadata.ElementDefault` each carry independent copies. Existing assertions cover object identity, callback-scoped leases, and release counts. A separate runtime regression covers partial recursive clone failure where a later Retain fails and rollback Release also fails, leaving a retryable `PendingObjectReferenceCleanup`.

The current gap is proving that these two behaviors compose at the Host transaction boundary and through interpreter staging.

## Work packages

### P10-SA-1 — StageArray partial recursive Retain failure

- [ ] Build a nested UDT/object-array payload with at least three object leaves across scalar and nested-array fields.
- [ ] Inject Retain failure at a later leaf after earlier leaves have been acquired.
- [ ] Inject a rollback Release failure for one earlier leaf.
- [ ] Assert StageArray returns the original acquisition error and preserves the pending cleanup handle.
- [ ] Assert Host transaction Close is not invoked while callback snapshot cleanup remains pending.
- [ ] Retry adapter cleanup and assert every acquired lease is released exactly once.
- [ ] Close source array and metadata default independently; assert source leases are released exactly once.

### P10-SA-2 — Reentrancy and panic composition

- [ ] Repeat the partial-retain scenario when the Host StageArray callback panics.
- [ ] Verify panic containment does not discard pending cleanup ownership.
- [ ] Verify reentrant cleanup registration is retained for a later Close pass and is not retried twice in one pass.
- [ ] Verify Host Close remains behind the cleanup barrier.

### P10-SA-3 — End-to-end transaction path

- [ ] Exercise transactional ReadArray -> interpreter array staging -> StageArray -> Commit.
- [ ] Repeat with Rollback and verify no staged object lease escapes.
- [ ] Verify array value and metadata defaults are published/rolled back atomically.
- [ ] Verify failed cleanup remains retryable after Commit/Rollback outcome is already terminal.
- [ ] Add assertions for exact Retain/Release counts, object identity, and transaction Close ordering.

## Validation gate

- [ ] Run focused Go tests on a functioning Go 1.23 runner.
- [ ] Run `go test ./...`.
- [ ] Run `go test -race ./...`.
- [ ] Run `go vet ./...`.
- [ ] Verify gofmt and Windows native Automation workflow with accessible step logs.

Recent Actions attempts have returned failed jobs with `steps: null` and no downloadable logs. This is infrastructure/diagnostic uncertainty, not evidence of a source-level test failure and not a passing test. Do not mark any validation item complete until the corresponding runner output is available.

## Scope boundary

This work remains in the VBA runtime and host-neutral transaction adapter. It does not implement Excel/Word/PowerPoint document behavior. The user's existing Go Office kernel remains the future integration target behind an adapter.

## Implementation update — 2026-12-10

- [x] Adapter retains `PendingObjectReferenceCleanup` returned by failed recursive clones.
- [x] Adapter Close retries clone rollback handles before callback-snapshot Variant cleanup and before Host transaction Close.
- [x] Applied the shared cleanup path to scalar Read/Stage and array ReadArray/StageArray clone failures, not only StageArray.
- [x] Added StageArray and ReadArray regressions with a later nested Retain failure and an injected rollback Release failure.
- [x] Extended StageArray regression so the first Adapter Close retry also fails; the second Close must retry the same handle successfully before Host Close.
- [ ] Execute focused tests and full validation on a runner with accessible logs.

The latest Actions run failed for both Go 1.23 and Windows Automation jobs, but the job payload has `steps: null`, `logs_url: null`, and fetching logs returns `BlobNotFound`. No compile or test result can be inferred. The new tests and implementation are committed, but validation remains open.


## Follow-up test — StageArray cleanup barrier

- [x] Added `TestStageArrayPartialNestedCloneRollbackKeepsHostTransactionOpenUntilRetry` covering a nested UDT scalar reference plus nested object-array reference in both the array element and metadata default.
- [x] Injected a later Retain failure and a rollback Release failure; assert the Host transaction is not closed before adapter cleanup retry.
- [ ] Confirm focused test, full suite, race suite, vet, and Windows native Automation on a runner with accessible logs.

The test commit is `fd03d938ce6f4f8b8e9b777d8f8dad0bad13f807`. Its Go Actions run `48480824573` failed for both Go 1.23 jobs, but the job payload again contains `steps: null` and `logs_url: null`; this does not establish whether the source compiled or which assertion failed. Do not mark validation complete.
