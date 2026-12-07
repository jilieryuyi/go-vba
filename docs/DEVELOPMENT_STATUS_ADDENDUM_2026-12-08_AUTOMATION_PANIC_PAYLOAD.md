# Development status addendum — Automation panic payload preservation (2026-12-08)

- [x] Preserve the original non-error panic payload from Automation clone providers in a typed error.
- [x] Keep error-valued panic payloads discoverable through errors.Is and errors.As.
- [x] Preserve reverse-order rollback when an earlier acquired COM reference panics during Release.
- [x] Retain failed rollback cleanup for explicit retry and verify successful retry is idempotent in regression coverage.
- [ ] Execute focused runtime tests and go test ./... on an allocated runner.
- [ ] Execute go test -race ./..., go vet ./..., and Windows native Automation tests.

Implementation: AutomationPanicError in internal/runtime/automation_value.go.
Regression: TestCloneOwnedAutomationValuePreservesNonErrorPanicPayloadAndRollbackRetry.

Commits: production 48e493d9f5eab1389b5758eead01e297da4c58d9; regression b230bce5b6108ba2c079d4133db3918c715eacb8.

## CI observation

The push workflow for the production commit (run 47868134279) failed before runner allocation. Both Linux and Windows jobs reported runner_id=0 and steps=[]. No Go formatting, compilation, tests, race detector, vet, or native Automation checks executed. This is an infrastructure startup failure and must not be represented as a source-level failure or a passing validation.

## Follow-up — nil-panic detection and regression coverage

- [x] Replace recover-value nil checking with an explicit normal-completion flag, so panic(nil) is recognized even under GODEBUG=panicnil=1.
- [x] Extend the test provider to emit arbitrary panic payloads, including nil and structured non-error values.
- [x] Add a subprocess regression that starts with GODEBUG=panicnil=1 and asserts the nil payload is retained in AutomationPanicError.
- [ ] Execute focused and full Go tests; CI has continued to fail before runner allocation (runner_id=0, no steps), so this batch remains unverified.

Commits: 597fb99e6ae8229698d5275d596cfae846075c76, 4acd7a062d7e6728286f263d96f6c9f87b2c1e19, 1fe7b64d15906af13a974c68efd0da2c50bf51e4, 68c653a3c58ceecc863ca531165c10f851755f44.

## Follow-up — cleanup callback panic(nil) preservation

- [x] Added AutomationResourceCleanupPanicError to preserve arbitrary native cleanup panic payloads.
- [x] Preserve errors.Is classification for ErrAutomationResourceCleanupPanicked and error-valued panic causes.
- [x] Replaced recover-result checking with an explicit completion flag in runAutomationResourceCleanup.
- [x] Added regression coverage for structured non-error payloads and a subprocess using GODEBUG=panicnil=1.
- [ ] Execute focused/full tests and race tests. Latest CI attempts have failed before runner allocation; validation is still pending.

Commits: 6aa04ab3b6f248e45ef6d6a90b58028f7aee019b, c2a16ddfa65c275fc7986f0684d3f32909311ef8.

## Follow-up — DispatchReference callback panic preservation

- [x] Added DispatchReferenceCallbackPanicError with operation context and original panic payload.
- [x] Protected identity callbacks and lifecycle validation with completion-state panic detection.
- [x] Added a regression for a nil panic from DispatchReferenceIdentity.
- [ ] Execute runtime tests and race tests; recent Actions jobs still fail before runner allocation.

Commits: 3403672397df0f3e0ab7cdb943fe78890617253d, 9a9123b760cf94d2d24341fd521757938a74ca73.

## CI retry observation — 2026-12-08

- Latest push run 47870002778 initially failed with runner_id=0 and no steps for both Linux and Windows jobs.
- Failed jobs were re-run (attempt 2); the retry is currently queued. No test result is available yet.
- Do not mark the runtime validation checklist complete until the retry allocates runners and publishes actual step logs.

## Follow-up — Windows native callback panic boundary

- [x] Added NativeAutomationCallbackPanicError with operation context, original panic payload, and error unwrapping.
- [x] Centralized completion-flag panic detection in runNativeAutomationCallback; this detects panic(nil) under legacy GODEBUG=panicnil=1.
- [x] Updated MTA/STA resource scopes and apartment task execution to use the shared boundary while always closing registered resources.
- [x] Updated FindConnectionPoint, Advise, and Unadvise native call wrappers to preserve typed panic causes.
- [x] Preserved Advise cookies and retryable subscription ownership when the native callback panics after writing the cookie.
- [x] Added Windows regressions for panic(nil), Advise cookie retention, Unadvise retry, and STA scope cleanup after panic.
- [ ] Run gofmt, Linux tests/race/vet, and Windows native tests. CI runner allocation remains the outstanding validation dependency.

Commits: 258bdda094a630354a6586bcbfae852f72045c59, 9310faf337b01a3c8c207acc9f9550afd83214f5, 0e78fb2696511576450f66da155ea6713d36fcab, 22540907087ccc147d899f8536ef4bbb8c414f2e, 4064b938a91f2ce133f0b9afcfbe00316a5a2f53, 631ebedddb0175d162865fbe62e2dd7d8c3bd0c1.

## Follow-up — Windows event sink and EXCEPINFO panic containment

- [x] Routed native IDispatch::Invoke through runNativeAutomationCallback; a panic(nil) can no longer return S_OK accidentally.
- [x] Split Invoke's core implementation from its panic boundary so callback-scoped ByRef cleanup and sink Release still run during unwinding.
- [x] Routed EXCEPINFO conversion through the same typed callback boundary; an error's Error() method or metadata conversion panic now maps to E_FAIL.
- [x] Added a native event handler panic(nil) HRESULT regression.
- [ ] Execute Windows tests and Linux full/race/vet suites when Actions runners are available.

Commits: bd85453994e142e309bd16e9cd7bbc265971f103, d8f3a9da76f3f3c535071126dd57ce91ec749920.

- Compatibility follow-up: the IDispatch::Invoke wrapper retains the pre-existing EXCEPINFO panic description format while keeping the typed internal panic boundary (commit d84eda3cd0e34e0046980be052986cc18c1d5594).
- Latest CI run 47871368836 targets this follow-up and is queued; no job has executed yet.

## Follow-up — COM interface reference and IDispatch ABI panic containment

- [x] Routed IUnknown::AddRef, Release, and QueryInterface through NativeAutomationCallbackPanicError; panic payloads remain discoverable with errors.Is/errors.As.
- [x] QueryInterface now compensates for a non-NULL output pointer written before callback panic. If compensating Release also panics, NativeAutomationQueryInterfaceError retains the cleanup scope for RetryCleanup.
- [x] Unified failed-HRESULT and panic-path QueryInterface output cleanup.
- [x] Wrapped the event sink's native IDispatch::QueryInterface, AddRef, Release, GetTypeInfoCount, GetTypeInfo, and GetIDsOfNames entrypoints with HRESULT/refcount-safe panic boundaries.
- [x] Changed event sink registry lock handling to defer unlock during QueryInterface/AddRef and to release the lock safely before final native memory free during Release.
- [x] Added AddRef panic and partial QueryInterface output/Release-retry regression tests.
- [ ] Execute Windows native tests, Linux tests/race/vet, and gofmt once Actions runners are available.

Commits: f3c71d8d591235450815ea3d1a16373ccab87cd5, 37b8dfcaa6310607f2a0c6d7be316b2b9e8ba394, 27742466f3972231f85b2a0aa709571af11c8d2a, 4355278c0c18537f17bf66ed7d52df79ec212bc1, 578ff29bb65261c075c2d86f2c8aec58814fde7d, 5160f6d458454a6781a52777e563f1b9aef68b4c.

Latest Actions run 47872237828 failed before runner allocation (runner_id=0, steps=0); this is infrastructure failure, not a test result.

## Follow-up — SAFEARRAY close ordering and element-call panic safety

- [x] SAFEARRAY Close now stops before SafeArrayDestroy when a retained temporary VARIANT cleanup fails. The descriptor remains owned and the cleanup can be retried.
- [x] SafeArrayDestroy, SafeArrayPutElement, SafeArrayGetElement, and temporary VariantClear calls now pass through the shared native callback panic converter.
- [x] SafeArrayGetElement releases its active-read pin after a callback panic, and attempts to clear a partially written zero-initialized VARIANT output.
- [x] Added regressions proving that failed temporary cleanup prevents parent destruction until retry succeeds, and that a GetElement panic does not strand the active-read pin.
- [ ] Run Windows native tests and gofmt; Actions runner allocation remains unavailable.

Commits: bbb724be6ef0909480bd6d51d657ddac3e9b504b, cf7c8c9c71167abbb5def7cf95050904e7fcbd39, 15694bc775df6e7eabd2f0d38144f0554b169675, 014bd3f71eb7ecf3988c40df40adbccffb99e7af, 5dc65593e2d5abf9960ed9918b6d9e1c5388d618.

Latest Actions run 47873090300 failed before runner allocation (runner_id=0, steps=0); no test result is available.

## Follow-up — native ByRef cleanup panic containment

- [x] Native ByRef VARIANT cell cleanup now uses the shared callback panic boundary. A panic is returned as a typed callback error and the native cell remains allocated for retry.
- [x] ByRef Close and pure [out] initialization now protect BSTR release, IDispatch/IUnknown Release, and SAFEARRAY destruction from panics. Pointer cells are zeroed only after successful cleanup.
- [x] Added Windows regressions for VariantClear panic during Close and SafeArrayDestroy panic during pure [out] initialization; both verify pointer retention and successful retry.
- [ ] Run gofmt and Windows native tests when a runner is available.

Commits: 67918928bb65b8d50b328085496a686847977e88, bf2549b67fc286e9fc849d8a4e769ae80dfd377f, f1777259ac7c63cb99e47ced8c8f92866c7ffbb8.

## Follow-up — COM event ByRef replacement panic safety

- [x] Event ByRef interface replacement now contains panic from releasing the previous IDispatch/IUnknown pointer. If release fails, the caller slot remains unchanged and the newly AddRef'd replacement is disposed through the existing retry-aware cleanup path.
- [x] Event ByRef SAFEARRAY replacement contains panic from destroying the previous array. On failure, the new array's temporary resource scope is closed and the caller pointer is not overwritten.
- [x] Event ByRef VARIANT replacement contains panic from clearing the previous VARIANT. The caller VARIANT remains unchanged and the staged replacement is cleared on failure.
- [x] Added a regression proving VariantClear panic leaves the caller VARIANT unchanged, cleans the staged replacement, and permits a successful retry.
- [ ] Execute Windows native tests and gofmt when a runner is available.

Commits: 71a02725672b0c769571226c43adce62d5aa8ccf, 284518e158be12e14e82c3d0da9d0f8dea478d82.

## Follow-up — ByRef transaction conflict terminality

- [x] Native dispatch ByRef sync now retains the owned transaction after a failed commit so any transaction-private cleanup remains reachable and retryable.
- [x] Distinguishes an owned commit cleanup error (publication already happened) from a version conflict (publication did not happen).
- [x] Ordinary and owned version conflicts are terminal for the current native Invoke. Repeated SyncByReferences returns the original conflict instead of taking a fresh snapshot and replaying stale native memory over a concurrent runtime write.
- [x] Added regression coverage that repeats SyncByReferences after an ordinary-cell version conflict and verifies the conflict remains terminal.
- [x] Built a cross-family prepare/validate/publish coordinator for concrete owned and ordinary cells; see the mixed ByRef atomic publication follow-up below.
- [ ] Run gofmt and Windows native tests when a runner is available.

Commits: bc6a757eb2d6c3c371fd7964b0d8752d578beca2, 203346748611fc4a54a31cce4225326f1d0ee47e, 851cb3ce6d8c678c67905ab45ec7a8a773817b70.

## Follow-up — mixed owned/ordinary ByRef atomic publication

- [x] Added `commitAutomationByRefTransactions`, coordinating `AutomationOwnedReferenceTransaction` and `AutomationReferenceTransaction`.
- [x] Acquires both family commit locks in fixed order, locks participating cells in stable per-family identity order, validates all captured versions and declared types before mutating either family, then publishes both families before releasing cell locks.
- [x] Owned-value Release callbacks and transaction-private snapshot cleanup run after commit/cell locks are released. Post-publication cleanup failure retains the owned transaction and reports the typed committed-cleanup outcome.
- [x] Native DISPPARAMS sync prepares both transaction families before publication. Ordinary transaction creation/staging failures roll back staged owned values and retain cleanup obligations.
- [x] Added three Windows regressions: mixed success; ordinary conflict blocks owned publication; owned conflict blocks ordinary publication.
- [ ] Run gofmt, Windows native tests, Linux full/race/vet when a functioning runner is available.
- [ ] Consider an optional prepare/commit protocol for custom AutomationReference implementations; they and caller-storage callbacks remain external side effects outside the internal atomic boundary.

Commits: 1c8c544efe0023c411cb335b18012a4298d5661c, dba41869edf301bb068dfdf72ea9f5aef80badeb, b4c74d3428a89ed03f6b0c45fe3c3234932b1444, fa7e28c02f30096cb81ca2bb5e90202d486686ee, 50e5b39131c4e6682689aca364f46c73c6dece40, da7d4c5250158c8c4315e349ef7b93cea4b9db10.

## Follow-up — mixed transaction cleanup retry and lock-order stress

- [x] Added a mixed-family post-publication cleanup-failure regression. It verifies that an owned Release failure returns `AutomationOwnedReferenceCommitCleanupError`, while both owned and ordinary values remain published at version 1.
- [x] Retried the owned cleanup and verified the transaction remains Committed, cleanup becomes complete, and neither family is published a second time.
- [x] Added concurrent mixed-transaction commit contention coverage (12 workers × 16 iterations) with a bounded liveness assertion. Version conflicts are expected; setup/staging errors are not.
- [ ] Execute focused tests, race detector, gofmt, Windows native tests, and Linux full/vet suites on an allocated runner.

Commits: 53501c9d835d409117fabaae24eb7844c378cd52, ffba591db9768e36d8a635baf73a4dbccc09fe0e, 19a522db8cc579128686e00e1b24444b890d14e1.


## Follow-up — StageBatch clone rollback panic payload assertions

- [x] Preserve the original cleanup panic payload in the StageBatch regression and assert it through `errors.Is` and `AutomationResourceCleanupPanicError.Value`.
- [x] Assert lifecycle state before and after RetryCleanup, distinguishing cleanup completion from transaction terminality.
- [ ] Execute focused tests and the full validation matrix on runners that actually start.

Test commit: `8671306790423db917470ddd38d7bcb314af646d`.

CI run `47910646958` failed for both Go 1.23 jobs with `runner_id=0` and empty step lists. Documentation run `47910738998` also failed before runner allocation. These are infrastructure failures with no source-level test output; the regression remains unverified.

## Follow-up — adapter-facing AutomationReference callback panic containment

- [x] Added typed AutomationReferenceCallbackPanicError with operation context and original panic payload.
- [x] Guarded AutomationReference.Read and AutomationReference.Write with completion-state detection, including panic(nil).
- [x] Routed ByRef reads during AutomationValue validation/conversion and native ByRef initial snapshot construction through the guarded read boundary.
- [x] Routed native ByRef synchronization writes and cleanup-time zeroing writes through the guarded write boundary.
- [x] Added cross-platform regression coverage for structured panic payloads, error unwrapping, panic(nil), and ByRef validation/conversion integration.
- [ ] Execute formatting, focused/full tests, race detector, vet, and Windows native Automation tests on allocated runners.

Implementation commit: d0e9302f4697b3576bd4093ca9ea302e0cc53a26.
Windows bridge commit: cc7632015cc1d20950cec19a25479257985be0c1.
Regression commits: 512237a9c61076be75763f0df6ff3237660c0be9, 24a1487ae4cd624cabe817635025d2148a3c189a.
Documentation commit: c034880ac20b5d15a318e2442c2f129a302770da.

Validation follow-up commits: `9dc0d94af7390494b9e3f5d6ecbbd5bf356de2ba`, `fc3c0e22e445bdb5e402994371e2bc6cebc26a23`.

- [x] Hardened Automation and DispatchReference panic error formatting against hostile Stringer/error payloads that panic while being formatted.
- [x] Added regression tests for panic(nil) in Write and secondary panic during diagnostic formatting.

- [x] Extended safe panic-payload formatting to Automation clone failures and native resource cleanup failures.
- [x] Added hostile Stringer regression tests for AutomationPanicError and AutomationResourceCleanupPanicError.
- [x] Added interpreter-level safe panic diagnostics for Host callbacks and cleanup callbacks.
- [x] Added completion-flag panic detection for context cleanup, Host identity callbacks, and adapter write-back, including `GODEBUG=panicnil=1` coverage.
- [ ] Run interpreter and full repository test suites on an allocated runner.

- [x] Added completion-flag panic containment to shared interpreter object-reference AddRef/Release boundaries, including `panic(nil)`.
- [x] Added subprocess regression coverage under `GODEBUG=panicnil=1` for both object-reference callback directions.
- [ ] Run gofmt, focused interpreter tests, full repository tests, race detector, vet, and Windows native Automation tests on an allocated runner.

- [x] Added end-to-end procedure activation regression for ByVal Release `panic(nil)` during propagation of an unrelated Host panic; verifies original panic preservation, frame-state restoration, retained activation ownership, and context-close retry.

- [x] Added a dedicated procedure-activation integration regression for a ByVal Release callback that executes `panic(nil)` while an unrelated Host panic is unwinding; verifies the original panic, retained frame, restored call state, and ordered context-close retry.

- [x] Added procedure-panic restoration coverage for caller Resume Next continuation metadata, Static-local activation state, module options/scope, variable environment, and project/call/execute depths after a callee installs its own error handler and panics.

- [x] Added nested class-method panic coverage proving the enclosing `Me` object is restored before the caller continues after recovering a nested panic.


## Next implementation batch — activation cleanup failure isolation

The panic-restoration regressions now cover caller execution metadata and nested class `Me` restoration. The next batch should move beyond successful cleanup during unwinding and exercise cleanup failures that occur while a procedure activation is already unwinding:

- [ ] Define and test the precedence rule when both the procedure body and a ByVal/object/temporary cleanup callback panic. Preserve the primary execution panic and retain every failed cleanup obligation for retry.
- [ ] Verify cleanup is attempted in reverse acquisition order, stops or continues only according to the documented ownership dependency, and never releases the same reference twice after a partial retry.
- [ ] Add table-driven coverage for cleanup callback outcomes: ordinary error, error-valued panic, non-error panic payload, and `panic(nil)` under `GODEBUG=panicnil=1`.
- [ ] Verify the caller's module, variable environment, `Me`, `On Error` continuation, Static-local activation, and execution depths remain restored even when cleanup itself fails.
- [ ] Run focused interpreter tests, `go test ./...`, `go test -race ./...`, `go vet ./...`, and Windows native Automation tests. Do not mark validation complete until a runner actually executes test steps.

Scope boundary: this batch remains in the VBA runtime and its generic Host/Automation boundary. It must not introduce an Office object model or duplicate the separate Go Office kernel.


## Implementation — procedure activation teardown panic boundary

- [x] Added `closeProcedureActivation` as a final panic boundary around activation Environment.Close.
- [x] Convert an unexpected teardown panic, including `panic(nil)`, into `InterpreterCallbackPanicError` using completion-state detection.
- [x] Preserve error-valued panic payloads through `Unwrap`, so `errors.Is` and `errors.As` remain useful.
- [x] Updated procedure invocation cleanup to retain the activation whenever teardown returns an error. This prevents an unexpected cleanup panic from replacing the primary procedure panic during unwinding.
- [x] Added focused unit coverage for ordinary cleanup errors, error-valued panic payloads, `panic(nil)`, and nil cleanup callbacks.
- [ ] Run `gofmt`, `go test ./internal/interpreter`, `go test ./...`, race detector, and vet. Local execution was unavailable because the environment could not resolve github.com; no test pass is claimed.


## Follow-up implementation — retry boundary symmetry

- [x] Context teardown now retries retained procedure activations through the same `closeProcedureActivation` panic boundary used during normal procedure unwind.
- [x] This keeps both cleanup paths consistent: a teardown panic is surfaced as a retryable interpreter cleanup error rather than escaping `EvaluationContext.Close` and bypassing its normal error aggregation.
- [ ] Validate with the full Go test suite, race detector, vet, and Windows Automation runner; no execution result is available for this commit yet.


## Follow-up regression coverage — panic during retained activation retry

- [x] Added an interpreter-level regression test for the full lifecycle: a procedure panics, its ByVal activation cleanup fails, the first `EvaluationContext.Close` retry panics inside Host Release, and a later `Close` completes the retained activation.
- [x] The test checks that the failed activation remains queued after the panic, the caller-owned reference is still independently released, and the activation reference succeeds exactly once on the subsequent retry.
- [ ] Test execution remains pending; the GitHub Actions workflow has not yet reported a run for these commits.


## Follow-up regression coverage — cleanup batch isolation

- [x] Added a multi-callback teardown test proving a panic in one rejected Host transaction cleanup does not prevent later independent callbacks in the detached batch from running.
- [x] Verified only the failed callback remains queued; the successful sibling is not invoked again on the next `EvaluationContext.Close`.
- [x] Added explicit `panic(nil)` coverage for the context cleanup callback boundary, including retry to successful closure.
- [ ] Execute `go test ./internal/interpreter`, `go test ./...`, `go test -race ./...`, and `go vet ./...` in a Go-enabled environment; no test execution is claimed by these commits.


## Follow-up regression coverage — ByVal argument batch binding

- [x] Added a two-parameter procedure invocation test where the first ByVal object snapshot is acquired successfully and cloning the second parameter fails.
- [x] Verified activation teardown still attempts to release the first parameter snapshot even though binding aborts before procedure execution.
- [x] Injected a transient Release failure and verified the activation frame remains queued for `EvaluationContext.Close`, then releases successfully on retry.
- [ ] Run the focused interpreter test and full Go test/race/vet suites in a Go-enabled environment; execution remains pending.


## Follow-up regression coverage — composite ByVal snapshots

- [x] Added a procedure-binding regression for a ByVal Array containing an Automation object reference, followed by a later parameter whose object-reference clone fails.
- [x] Added the corresponding nested UDT-field case to verify ownership cleanup traverses composite values, not only top-level Object Variants.
- [x] In both cases, injected a transient Release failure and verified the activation remains retryable until `EvaluationContext.Close` completes cleanup.
- [ ] Execute focused and full Go test/race/vet suites in a Go-enabled environment; no execution result is available yet.


## Follow-up regression coverage — panic during composite ByVal cloning

- [x] Added a procedure-level Array ByVal case where an early element clone succeeds and a later element's host clone callback panics.
- [x] Verified the panic is converted at the interpreter callback boundary, while the partial-clone rollback handle remains discoverable and attached to the activation environment.
- [x] Injected two transient Release failures to exercise both immediate rollback and activation teardown; the remaining acquisition is then released by `EvaluationContext.Close`.
- [ ] Execute focused and full Go test/race/vet suites in a Go-enabled environment; no execution result is available yet.


## Follow-up regression coverage — repeated object aliases in composite values

- [x] Added a runtime test placing the same Host object identity in four positions across a nested Array graph.
- [x] Verified each occurrence obtains its own independent object-reference lease; alias identity does not collapse distinct VBA reference occurrences into one ownership token.
- [x] Verified teardown releases the four leases in exact reverse acquisition order and a repeated close does not release any occurrence twice.
- [ ] Execute focused and full Go test/race/vet suites in a Go-enabled environment; no execution result is available yet.


## CI observation — repeated-alias regression commit

- GitHub Actions run [47921823883](https://github.com/jilieryuyi/go-vba/actions/runs/47921823883) for commit `5ada2f9813b94fd7bf7dc825808dbf2ebec09d25` completed with conclusion `failure`.
- Both reported jobs (`Windows native Automation (Go 1.23)` and `Test (Go 1.23)`) were marked failed. The job log endpoint returned 404 and the step summaries were empty, so the failure cause cannot currently be attributed to this test or to the runner.
- Treat this commit as **CI not verified** until a rerun with accessible logs or an independent Go test run identifies the cause. Do not interpret the failure as a confirmed code regression, and do not mark the test as passing.


## Follow-up regression coverage — allocated Array default ownership

- [x] Added an allocated three-element Array whose declared element default and all three stored elements refer to the same Host object identity.
- [x] Verified the default and each element acquire four distinct ownership leases, rather than collapsing by object identity.
- [x] Verified release order is the reverse of acquisition (elements from high to low, then declared default), and repeated close is idempotent.
- [ ] Execute focused and full Go test/race/vet suites in a Go-enabled environment; no execution result is available yet.

## CI rerun observation

- The rerun of Actions run [47921823883](https://github.com/jilieryuyi/go-vba/actions/runs/47921823883) also completed with `failure` (attempt 2); both jobs were marked failed.
- The job-log endpoint again returned 404 and step summaries were empty. The failure cause remains unknown; do not attribute it to the newly added tests without diagnostic output.
- A fresh test run after the Array-default regression was added is still required.
