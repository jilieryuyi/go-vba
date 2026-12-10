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

- [x] Added `TestStageArrayCallbackPanicAndSnapshotReleaseFailureRemainRetryable`: the Host StageArray callback panics after receiving the borrowed snapshots, then one native Release fails during callback-snapshot teardown.
- [x] Assert the panic is surfaced as an invocation error while the failed snapshot remains in the adapter cleanup queue.
- [x] Assert Host Close is not called until a later Adapter.Close retries and completes the pending Release.
- [ ] Add a deterministic reentrant registration case where a Release callback registers a second cleanup handle during a detached retry batch; verify it is deferred to the next Close pass and not retried twice in the same pass.
- [ ] Verify end-to-end interpreter array staging with both Commit and Rollback.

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


## Correction to the previous follow-up entry

The temporary test file `host_argument_stage_array_partial_clone_cleanup_test.go` and its dedicated test were removed because the existing `host_argument_stage_array_partial_nested_clone_failure_test.go` already covers the same adapter cleanup barrier with broader ReadArray/StageArray cases and explicit retry failures. The earlier README link was also removed. The relevant coverage remains in the existing regression file; no test coverage is being claimed from the removed file.

## Validation note — 2026-12-10

- The latest Actions run for test commit `160e9f48e7b2e83cb5d93085c7d587c729c3f0f9` is `48481212598`, conclusion `failure`.
- Both Go 1.23 jobs failed, but their step summaries are empty and log downloads return `BlobNotFound`.
- A local clone/test attempt could not start because this execution environment cannot resolve `github.com`.
- Consequently, neither the new focused test nor the full suite is verified. Do not interpret the missing logs as proof of a code failure or as a pass.


## Panic + Release test fixture correction

- [x] Corrected the panic/Release regression fixture to use a nested UDT builder backed by `partialCloneFailureOwner`, matching the ownership counter used by the failure injection. The earlier draft passed that owner to a helper whose parameter was a different owner type.
- [x] Added an explicit assertion that the Host `StageArray` callback was entered exactly once before the injected panic.
- [ ] Compilation and execution still pending. Latest Actions run for `e34d529e4be3c00e79cf53e7d754d6c92dbdd09b` is `48481920488`; both Go 1.23 jobs report failure with no step summaries. The failed jobs have been re-run to request fresh logs, but no successful validation is available yet.


## P10-SA-3 — Interpreter failure after local array mutation

- [x] Added `TestExternalHostAdapterSessionRollsBackInterpreterArrayMutationBeforeStage` to `host_argument_transaction_external_conformance_test.go`.
- [x] The VBA procedure mutates an array element, changes its bounds with `ReDim Preserve`, writes a new element, and then raises a VBA runtime error.
- [x] The regression asserts the Host array contents, original bounds, and metadata remain unchanged; transaction lifecycle is Begin/Commit/Rollback/Close = 1/0/1/1.
- [ ] Run focused test, full Go suite, race suite, vet, and Windows Automation. The test commit's Actions run is pending at the time this entry was authored.


### Validation update for interpreter array rollback regression

The test commit `c869a6194758f9a36c4eec21699c978511399f17` triggered Actions run `48482251631`, which completed with failure in both Go 1.23 jobs. GitHub again returned `steps: null`; both job-log downloads returned `BlobNotFound`. Failed jobs were re-run to request fresh diagnostics, but no source-level result is available. The new regression, full suite, race suite, vet, and Windows Automation remain unverified.


## P10-SA-3 — Host Commit failure after successful array staging

- [x] Added `TestExternalHostAdapterSessionArrayCommitFailureDoesNotPublishStagedArray`.
- [x] VBA mutates an array element, resizes it with `ReDim Preserve`, and writes a new element; the Host transaction then returns a definitive Commit error.
- [x] The regression checks the original Host contents, bounds, and metadata remain unchanged; the Commit error is preserved and is not mislabeled as an unknown outcome.
- [x] It asserts the terminal lifecycle is Begin/CommitAttempts/Commit/Rollback/Close = 1/1/1/0/1.
- [ ] Compile and run focused/full/race/vet/Windows Automation validation; CI logs remain inaccessible in this environment.


### CI status — staged array Commit failure regression

Actions run `48482502248` for test commit `52c7fa9f4ebb363c3b48eadde2b6ac6213835fae` completed with failure in both Go 1.23 jobs. The job payload again exposes `steps: null`, so no failing step or test can be identified. Failed jobs were re-run to request fresh diagnostics. This does not establish whether the new test compiles or passes; validation remains pending.


## P10-SA-3 — Host-owned nested array references outlive callback leases

- [x] Added `TestStageArrayHostOwnedNestedUDTGraphOutlivesCallbackLeases` in `host_argument_stage_array_ownership_test.go`.
- [x] The simulated Host callback clones both the staged array and `ElementDefault` into Host-owned storage using `CloneOwnedObjectReferences`.
- [x] The test verifies nested scalar-object and object-array edges preserve identity after adapter Close, and that callback snapshot cleanup does not release Host-owned leases.
- [x] It checks separate cleanup phases: callback snapshots, Host-owned graph, and source graph, with exact aggregate Retain/Release accounting.
- [ ] Execute focused and full validation; GitHub Actions has not supplied usable job-step logs for recent commits.


### CI status — Host-owned nested array reference regression

Actions run `48482856475` for code commit `01b759e157ad638c8d7e52bd2fd1baa8189ff45b` completed with failure in both Go 1.23 jobs. The job payload reports `steps: null`; the dedicated step endpoint returned empty step arrays, so there is no failing command or test output to inspect. Failed jobs were re-run to request fresh diagnostics. No test pass or source-level failure is inferred from this result.


## P10-SA-3 — Commit failure and retryable Host-owned nested graph cleanup

- [x] Added `TestStageArrayCommitFailureRetriesHostOwnedNestedGraphReleaseBeforeCloseCompletes` in `host_argument_stage_array_ownership_test.go`.
- [x] The Host transaction retains its own nested UDT/object-array graph during `StageArray`, then returns a definitive Commit error.
- [x] The Host's first Close injects a native Release failure while disposing its persistent staged graph. The adapter must return the cleanup error and remain retryable rather than marking itself closed.
- [x] A second Close retries the Host-owned release; a third Close is idempotent. The test separately releases the source graph and checks the final Retain/Release balance.
- [ ] Compile and execute the focused test and broader validation; no usable CI step output is currently available.

### CI status — Commit failure with Host-owned nested cleanup retry

Actions run `48483195210` for code commit `a78aec32b7a314ebe35fa16e127d99a78cd83ac0` completed with failure in both Go 1.23 jobs. The job payload reports `steps: null`; no test command or compiler output is available. The result does not establish a source-level failure or a passing test. Failed jobs were re-run to request fresh diagnostics.


## P10-SA-3 — Concurrent adapter Close barrier

- [x] Added `TestPublicHostTransactionAdapterRejectsConcurrentCloseAndPreservesIdempotence`.
- [x] The first Close is held inside the underlying Host callback while a second Close races in.
- [x] The second caller must receive `ErrInvalidHostArgumentTransaction`; it must not enter Host Close concurrently or trigger duplicate cleanup.
- [x] After the first Close completes, another Close is idempotent and the Host callback count remains exactly one.
- [ ] Run focused, race, full-suite, vet, and Windows Automation validation; recent Actions job logs remain unavailable.


### CI status — concurrent adapter Close regression

Actions run `48483555137` for code commit `72fccdc7329475a64d777339dc6c73df0a04f116` completed with failure in both Go 1.23 jobs. Both job payloads report `steps: null`; the failed jobs were re-run to request fresh diagnostics. No compiler/test output is available, so this run does not establish whether the regression passes or fails at source level.


## P10-SA-3 — Close waits for active StageArray

- [x] Added `TestPublicHostTransactionAdapterCloseWaitsForActiveStageArray`.
- [x] The test blocks inside the Host `StageArray` callback, waits until the adapter has published `closeRequested`, and verifies one active operation remains.
- [x] While that operation is active, Close must remain blocked and the underlying Host Close callback must not run.
- [x] After StageArray exits, Close proceeds exactly once; source array and metadata leases are then independently released.
- [ ] Focused, race, full-suite, vet, and Windows Automation execution still require usable CI diagnostics or a local Go toolchain.


### CI status — active StageArray Close barrier

Actions run `48483898821` for test commit `c3c99f6e358cc60821db9543f797452d0131a779` reported both Go 1.23 jobs as failed, with `steps: null` and no diagnostic output. Failed jobs were re-run; the rerun was accepted, but fresh job results were not yet available at the time of this note. This is an infrastructure/diagnostic limitation, not evidence that the new test passed or failed at source level.


## P10-SA-3 — Reentrant cleanup registration during Close

- [x] Hardened adapter Close: after retrying detached clone/stage cleanup batches, it rechecks both pending queues under the lifecycle mutex before invoking the Host transaction's Close callback.
- [x] If a Release callback registers a new cleanup obligation during a detached batch, Close returns a retryable barrier error and leaves the new obligation queued; Host Close is not called.
- [x] Added `TestPublicHostTransactionAdapterCloseDefersReentrantCleanupUntilNextPass`: the first Close releases a lease whose callback registers another owned snapshot; the second Close drains that snapshot and invokes Host Close exactly once; a third Close is idempotent.
- [ ] Focused, race, full-suite, vet, and Windows Automation validation remain pending until Actions provides usable job-step output.


### CI status — reentrant cleanup registration barrier

Actions run `48484375700` for test commit `a9210571acefa81aafc9283ef89f5ea34938e552` completed with both Go 1.23 jobs marked failed. Both job records again expose `steps: null`; failed jobs were re-run, but no usable compiler or test output was returned. The new regression and the full validation matrix therefore remain unverified.
