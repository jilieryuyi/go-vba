## 2026-12-07 — Nested transactional ByRef alias coverage

- [x] Add Host transaction regression for two aliased scalar ByRef arguments forwarded through nested procedure frames.
- [x] Verify live alias reads/writes and one final Host publication/version increment.
- [x] Verify one canonical Host transaction location and one Begin/Commit/Close lifecycle.
- [ ] Execute interpreter tests and race detector on an allocated runner.
- Commit: `aa934a88c91821de1f112a2a9d0934ca5282b93b`.

## 2026-12-07 — Recoverable transaction identity snapshot

- [x] Reuse descriptor-preflight CoordinatorID for operation fingerprint generation.
- [x] Add regression test that fails if Coordinator.Identity is invoked more than once.
- [x] Verify recoverable BeginOperation path is selected without legacy Begin fallback.
- [ ] Execute interpreter tests and race detector on an allocated runner.
- Commits: `186605a6aedceb7936970277c20cae234606d73b`, `a73eac1d8c1797d45793d6f6a9aee289b772ff2c`.

## 2026-12-07 — Source-cell cleanup after rollback retry

- [x] Assert the source owner retains an independent Release failure after transaction snapshot cleanup.
- [x] Assert Cell.Close surfaces the late failure and Cell.RetryCleanupStatus drains it.
- Commit: `8fe073ed4098c17c75b495d881913825525b0e47`.

## 2026-12-07 — Rollback/conflict cleanup lifecycle regressions

- [x] Verify Rollback terminal state survives failed snapshot Release and cleanup retry.
- [x] Verify Conflicted terminal state survives failed snapshot Release and cleanup retry.
- [x] Verify Write publication/version change remains visible when superseded-owner Release fails.
- [ ] Execute runtime tests and race detector on an allocated runner.
- Commits: `5b05e8877974ced62e8fc96aee616aac253fc544`, `945854a37e0f326748c460c1d2dd5eec63a8f7df`.

## 2026-12-07 — Multi-cell transaction atomicity regressions

- [x] Cover successful publication across multiple cells.
- [x] Cover conflict in a later sorted cell and assert no partial staged publication.
- [x] Assert final cell versions and transaction lifecycle status.
- [ ] Execute Go tests and race detector once GitHub Actions runners are available.
- Commit: `96f6bf2d8d5c3fe8e5391405677e9b65857d9b37`.

## 2026-12-07 — Explicit transaction lifecycle status

- [x] Add explicit Active/Committed/RolledBack/Conflicted transaction outcomes.
- [x] Expose LifecycleStatus separately from RetryCleanupStatus.
- [x] Preserve committed outcome when post-publication Release cleanup is pending.
- [x] Add lifecycle regressions for commit, retry, rollback, conflict, and in-flight cleanup.
- [ ] Run Go tests, race detector, vet, and Windows Automation on an allocated runner.
- Commits: `18e6d8de`, `f89edd63`, `3a70e00a`, `ead85f90`.

- [x] Update re-entrant Commit/Stage regression for serialized deferred Release callbacks (`49a46711`).
## 2026-12-07 — Serialize single-owner transaction cleanup

- [x] Include Stage replacement and rejected-stage single-owner Release callbacks in transaction cleanupMu serialization.
- [x] Queue re-entrant/concurrent single-owner cleanup without blocking callbacks.
- [x] Preserve stable cleanup ordering when queuing deferred owners.
- [x] Add regression proving RetryCleanupStatus cannot report complete during a Stage replacement Release callback.
- [ ] Verify Go tests, race detector, vet, and Windows Automation on an allocated runner.
- Commits: `e6db7acd`, `f31bac87`.

## 2026-12-07 — Cell cleanup completion status API

- [x] Add non-blocking `AutomationOwnedReferenceCell.RetryCleanupStatus` with explicit complete/incomplete result.
- [x] Keep `RetryCleanup` backward-compatible as an error-only wrapper.
- [x] Include active-owner pending cleanup and in-progress state in completion reporting.
- [x] Add re-entrant status regression covering rollback Release failure and successful retry.
- [ ] Verify Go tests, race detector, vet, and Windows Automation on an allocated runner.
- Commits: `b1674c0d`, `c9d214e0`, `8c5ef2f4`.

## 2026-12-07 — Reentrant Close during active-owner cleanup retry

- [x] Add regression for a rollback Release callback that re-enters cell.Close during cell.RetryCleanup.
- [x] Assert no deadlock, exactly-once rollback/source Release, and idempotent subsequent retry.
- [ ] Verify Go tests, race detector, vet, and Windows Automation on an allocated runner.
- Commit: `c4eb43a0`.

## 2026-12-07 — Active cell owner snapshot rollback retry

- [x] Extend cell-level RetryCleanup to drain pending nested-clone rollback scopes retained by the still-active owner.
- [x] Add regression for Read clone failure after partial nested AddRef/Clone acquisition and one injected rollback Release failure.
- [ ] Verify Go tests, race detector, vet, and Windows Automation on a runner.
- Commits: runtime `8c889777`, test `67fe27a4`, devlog `cbed1ec4`.

# Development status addendum — Automation ByRef cell LIFO retry (2026-12-07)

- Runtime change: pending AutomationOwnedReferenceCell values are now released in reverse acquisition order; failed entries are restored to acquisition order before reentrant queue merging.
- Regression: automation_owned_reference_cell_lifo_retry_test.go covers sequential A/B/C failures, C/B/A retry, idempotency, and reentrant registration of newer D while older A/B remain failed; the next retry must release D/B/A.
- Commits: test a86764f1; runtime fix 2106d99c; reentrant test c4063f27; reentrant devlog fe2acecc; interpreter tests 070fa722, fb5fc7cc, febc82a2; interpreter devlog 2d6e3f91; current handoff 062703b5; README index b44d15a6.
- Interpreter coverage: For Each control-variable writeback failures now have regression cases for Resume retry, Resume Next element skip, repeated Resume faults, and nested inner/outer enumerator preservation.
- Verification: Actions run 47774351000 for the reentrant runtime test failed both Linux and Windows jobs before any steps were created (steps=null, logs_url=null). No Go command ran. No successful test, formatting, race, vet, or Windows Automation result is available for the new interpreter tests either.
- Next: combine assignment writeback faults with nested body continuations and GoSub frames; then continue exact Resume retry semantics for nested Property Get/Let and broaden Err object compatibility.

- Added `internal/interpreter/class_event_unsubscribe_concurrency_test.go` (commit `1ebe5e9d`): 64 goroutines concurrently invoke the same class-event unsubscribe closure, followed by a post-race repeated call; the test asserts the listener registry is empty. This complements the existing test for concurrent subscription/snapshot churn by exercising contention on one unsubscribe handle. Devlog: `docs/DEVLOG_2026-12-07_EVENT_UNSUBSCRIBE_CONCURRENCY.md`. No push workflow run was returned for the test commit, so validation remains unconfirmed.

- Added `internal/interpreter/class_with_events_callback_concurrent_disposal_test.go` (commit `cf3952f2`): one goroutine holds a WithEvents callback lease while another disposes the instance; disposal must close future callback admission, retain the active lease, and complete only after the callback exits and disposal is retried. Devlog: `docs/DEVLOG_2026-12-07_WITH_EVENTS_CONCURRENT_DISPOSAL.md`. Validation remains pending.

- Added `internal/interpreter/class_event_snapshot_churn_concurrency_test.go` (commit `d08a719c`): 16 goroutines repeatedly subscribe, snapshot and invoke listener snapshots while concurrent mutations occur, then unsubscribe; asserts non-nil snapshot entries, actual callback execution, and an empty registry. Devlog: `docs/DEVLOG_2026-12-07_EVENT_SNAPSHOT_CHURN.md`. No workflow run was returned for this commit at inspection time; validation remains pending.

- Updated `RaiseEvent` dispatch to stop invoking a previously snapshotted handler list immediately after event ingress closes (`classInstance.isEventClosed`, protected by `eventMu`). Added `TestRaiseEventStopsSnapshotWhenEventIngressCloses`: first callback closes ingress through `detachWithEvents`, later callbacks are skipped, and the source is not falsely marked disposed. Commits: `3ff96cfb`, `15083fc1`. Devlog: `docs/DEVLOG_2026-12-07_EVENT_INGRESS_CLOSURE.md`. CI lookup returned no run at inspection time; tests/race detection remain unverified.

- Added panic containment at the host event callback boundary: `invokeEventHandler` converts callback panics into contextual errors; `RaiseEvent` retains fail-fast dispatch, and a panic does not dispose the source. Added `TestRaiseEventConvertsHandlerPanicToError` for returned error, stopping subsequent handlers, and source liveness. Commits: `7e4b9f09`, `3cbab013`, `9b09eee2`. Devlog: `docs/DEVLOG_2026-12-07_EVENT_HANDLER_PANIC.md`.

- Host event callback panic containment: `invokeEventHandler` converts callback panics into contextual errors; if the panic value is an `error`, it preserves cause identity through `%w` for `errors.Is/As`. `RaiseEvent` remains fail-fast and does not implicitly dispose the source. Tests: `TestRaiseEventConvertsHandlerPanicToError`, `TestInvokeEventHandlerPreservesPanickedErrorIdentity`. Commits: `7e4b9f09`, `3cbab013`, `9b09eee2`, `50c54b25`, `f3036d4f`. Devlog: `docs/DEVLOG_2026-12-07_EVENT_HANDLER_PANIC.md`. CI run `47783330322` failed in both jobs; both returned `steps: null`, no usable logs were available, and no local test/race execution was performed. Root cause remains unknown.

- Added `TestErrorFunctionMapsKnownAutomationHRESULTsToVBACatalog` in `internal/interpreter/err_object_test.go`. Covers `DISP_E_EXCEPTION` -> 440, `DISP_E_TYPEMISMATCH` -> 13, `DISP_E_DIVBYZERO` -> 11, `REGDB_E_CLASSNOTREG` -> 429, and direct positive error number 440. This locks down the existing HRESULT-to-VBA error catalog path; it does not change runtime behavior. Commit: `e74600cd`. Devlog: `docs/DEVLOG_2026-12-07_AUTOMATION_HRESULT_ERROR_CATALOG.md`.

- CI for commit `e74600cd`: run `47783615377` (#13249) failed in both Go Test and Windows native Automation jobs; API returned `steps: null` and no usable logs, so root cause is unknown. Failed-job rerun request was accepted, but no passing rerun has been confirmed. No local tests/race run performed.

- Added interpreter-level HRESULT/HostError mapping regression coverage in `internal/interpreter/runtime_errors_test.go`: wrapped `DISP_E_TYPEMISMATCH` maps to VBA error 13 while preserving host metadata and HRESULT/cause; explicit HostError number 91 overrides the wrapped HRESULT without discarding native diagnostics. Commit: `84c22c53`. CI lookup: [{"id":47783860589,"name":"Go","status":"completed","conclusion":"failure","run_number":13254,"jobs_url":"https://api.github.com/repos/jilieryuyi/go-vba/actions/runs/47783860589/jobs","logs_url":"https://api.github.com/repos/jilieryuyi/go-vba/actions/runs/47783860589/logs","workflow_id":434664864}]. No local tests executed.
- CI for `84c22c53`: run `47783860589` (#13254) failed in both jobs; job steps/logs unavailable (`steps: null`), root cause unknown. Failed-job rerun request accepted, no passing rerun confirmed. No local Go tests/race run.

- Added end-to-end `On Error Resume Next` coverage for a host object's failed Automation member call. VBA reads back Err.Number=13, Description="Type mismatch", Source, HelpFile, and HelpContext after the failing statement is skipped. Commit: `1302f43f`. CI lookup: [{"id":47784129490,"name":"Go","status":"completed","conclusion":"failure","run_number":13259,"jobs_url":"https://api.github.com/repos/jilieryuyi/go-vba/actions/runs/47784129490/jobs","logs_url":"https://api.github.com/repos/jilieryuyi/go-vba/actions/runs/47784129490/logs","workflow_id":434664864}]. No local tests executed.
- CI for `1302f43f`: run `47784129490` (#13259) failed in both jobs; no step logs were available (`steps: null`), cause unknown. Failed-job rerun request accepted; no passing result confirmed. No local test/race run.
- Added host Automation HRESULT handler lifecycle coverage: error 13 is visible in the handler, `Err.Clear` resets `Err.Number`, `Error()` retains the last error description, and `Resume Next` continues execution. Commit: `26026e9e`.
- Added regression coverage proving a failing VBA handler for a host Automation HRESULT does not recursively re-enter itself; handler failure propagates. Commit: `f8c8a7c6`.
- CI run `47784490319` (#13267): both jobs failed; step summaries empty and log retrieval returned BlobNotFound. Root cause unknown; failed-job rerun request accepted, not yet verified passing. No local tests executed.


- Added `internal/runtime/automation_owned_reference_cell_concurrent_retry_test.go` (commit `39715633`): concurrent cell-level `RetryCleanup` calls are serialized across an in-flight Release callback; the waiting pass must not double-release the owner, and the pending queues must drain. Devlog: `docs/DEVLOG_2026-12-07_AUTOMATION_CELL_CONCURRENT_RETRY.md`. Validation remains unconfirmed pending a runner-backed Go test result.

- Added `internal/runtime/automation_owned_reference_commit_rollback_concurrency_test.go` (commit `85eee8ce`): a concurrent Rollback must not block behind Commit's external Release callback, duplicate cleanup, or undo the already-published value; cleanup failure remains retryable. Devlog: `docs/DEVLOG_2026-12-07_AUTOMATION_COMMIT_ROLLBACK_CONCURRENCY.md`. Validation remains unconfirmed.

- Added `internal/runtime/automation_owned_reference_concurrent_commit_test.go` (commit `8b0a10fc`): eight concurrent Commit contenders must produce exactly one publication; losing calls promptly reject terminal state while the winner's external Release callback is blocked. Retryable cleanup must not change the committed value. Devlog: `docs/DEVLOG_2026-12-07_AUTOMATION_CONCURRENT_COMMIT.md`. CI validation remains unconfirmed.

- Deterministic conflict reporting fixed in `AutomationOwnedReferenceTransaction.Commit` (commit `91c24fa9`): validate snapshots in sorted cell identity order rather than map iteration. Regression: `internal/runtime/automation_owned_reference_conflict_determinism_test.go` (commit `9b368c56`) checks two conflicts supplied in reverse order still report the lexicographically first identity. Devlog: `docs/DEVLOG_2026-12-07_AUTOMATION_CONFLICT_DETERMINISM.md`.

- Added concurrent owned-reference Read/Write coherence regression `internal/runtime/automation_owned_reference_concurrent_read_write_test.go` (commit `667a8461`): 500 writes plus four concurrent readers verify every snapshot's value matches its captured version, and all read snapshots are closed. Devlog: `docs/DEVLOG_2026-12-07_AUTOMATION_READ_WRITE_COHERENCE.md`. CI execution still unverified.

- Fixed late ByRef snapshot cleanup racing cell Close: `closeSnapshot` now starts a serialized retry after retaining a failed cleanup obligation on an already-closed cell. Regression: `internal/runtime/automation_owned_reference_snapshot_close_race_test.go`. Source commit `a536e641`; test commits `748b26cb`, `7ac2cee6`, `f96919c9`; devlog `docs/DEVLOG_2026-12-07_AUTOMATION_SNAPSHOT_CLOSE_RACE.md`. Runner-backed test result still pending.

- Fixed late transaction Begin pinned-owner cleanup after source cell Close: deduplicated retention now triggers immediate serialized retry on a closed cell, and Begin propagates retry errors. Regression `internal/runtime/automation_owned_reference_late_pinned_cleanup_test.go`; commits `21eaf124`, `c1c14a0a`, `bb311b95`; devlog `docs/DEVLOG_2026-12-07_AUTOMATION_LATE_PINNED_CLEANUP.md`. Tests remain unverified pending runner-backed CI.

- Added deterministic Rollback versus in-flight Stage clone regression `internal/runtime/automation_owned_reference_rollback_stage_race_test.go` (commits `0797cdfd`, `469ebbce`): verifies Stage is rejected after Rollback, rejected candidate is released once, and transaction state is empty. Devlog `docs/DEVLOG_2026-12-07_AUTOMATION_ROLLBACK_STAGE_RACE.md` (commit `32d61081`). No source defect confirmed in this path; tests await runner-backed CI.

- Fixed a late cleanup reachability gap for Read racing Rollback: when the final pinned snapshot Release fails after transaction closure, Read reattaches the owner to transaction pending cleanup so RetryCleanup can retry it. Source `bfcec43c`; regression `internal/runtime/automation_owned_reference_read_rollback_cleanup_test.go` (`d8160a23`, `e20e3eb7`); devlog `f09e1381`. Runner-backed verification pending.

- Fixed direct cell Read racing Write: if a pinned old owner's deferred final Release fails after Write detaches it, Read reattaches the owner to cell.pending; if Close has already happened, it immediately retries cleanup. Source `0885923b`; regression `internal/runtime/automation_owned_reference_cell_read_write_cleanup_test.go` (`3bd3e5e8`); devlog `0d36795a`. CI/test execution pending.
