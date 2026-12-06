# VARIANT buffer concurrency and Invoke lifetime

Date: 2026-12-07

## Concurrent cleanup test

Added `TestNativeAutomationVariantArgBufferClearSerializesWithScopeClose`.

A native VariantClear callback is blocked while `buffer.Clear()` is active. A concurrent `scope.Close()` attempts the registered cleanup. The buffer mutex serializes the two operations, so the slot is cleared once. A subsequent scope.Close remains idempotent.

## Synchronous Invoke lifetime

`InvokeNativeAutomationDispatch` is synchronous. Its parameter buffer, result VARIANT, EXCEPINFO, argument-error storage, IID storage, dispatch pointer, and scope must remain valid until the native call and all post-call processing finish. ByRef write-back and EXCEPINFO completion occur before result decoding.

The scope owns native argument and result memory. Concurrently closing it during Invoke is therefore unsafe unless the scope itself coordinates active users. The next implementation step is an internal use lease, not merely a caller-side comment.

## Scope-use lease contract

Implement the lease at the resource-scope boundary and acquire it at the very beginning of `InvokeNativeAutomationDispatch`:

- `BeginUse() (release func, err error)` rejects a scope that is closing or already closed; otherwise it increments an active-use count under the same mutex that protects the closing state.
- The returned release function is idempotent and decrements the active-use count exactly once. It signals waiting Close callers when the count reaches zero.
- `Close()` transitions the scope to closing while holding the mutex, prevents new leases, waits for existing leases to drain, then runs cleanup callbacks. It must not hold the state mutex while invoking native cleanup callbacks.
- Concurrent Close calls must share one cleanup execution/result; a failed cleanup remains retryable under the existing retry contract. Do not let a second Close bypass an in-progress close.
- Avoid a self-deadlock: Invoke must release its lease on every return path (defer immediately after successful acquisition); cleanup callbacks must not synchronously call Close on the same scope.
- Preserve existing cleanup ordering, error identity/join behavior, panic recovery, and retry semantics.

If the current scope implementation cannot safely support a blocking Close without changing its public contract, introduce the smallest internal primitive and keep the public API backward-compatible.

## Required regression coverage

1. Close starts while a lease is held: Close must block and must not run cleanup early.
2. Releasing the lease unblocks Close; cleanup runs exactly once.
3. BeginUse racing with Close: either the lease wins and Close waits, or Close wins and BeginUse returns a stable closed/closing error. No intermediate state is allowed.
4. Multiple concurrent leases: Close waits for all of them.
5. Double release: active-use count is decremented once.
6. Multiple concurrent Close calls: no duplicate cleanup and consistent completion/error behavior.
7. Cleanup callback panic/error: preserve current recovery and retry guarantees.
8. Invoke returns an error at each pre-call/post-call failure point: lease is always released.
9. Blocking Invoke seam: start Invoke, overlap scope.Close, prove native argument/result memory remains live until Invoke completes.

Use deterministic channels/barriers rather than sleeps. Run the platform-independent scope tests under `go test -race ./...`; run Windows/amd64 native Automation tests on a Windows runner. Do not claim either suite passed unless the workflow result is available.

## EXCEPINFO cleanup

EXCEPINFO cleanup is registered with the scope before the COM call. Failure-path explicit cleanup errors are joined into the Invoke error; the registered cleanup remains available for scope.Close retry. On ByRef/fill error paths, immediate EXCEPINFO cleanup errors are not separately returned, but the registered scope callback retains the cleanup obligation and can report a failure during scope.Close.

## Validation

The Windows/amd64 concurrency test added in the preceding change was not executed in that session. No test pass is claimed.


## 2026-12-07 implementation — Automation scope-use leases

Implemented `AutomationResourceScope.BeginUse` with an idempotent release closure and an active-use counter protected by the scope mutex. `Close` marks the scope closed to new leases, waits for active users to drain, and only then snapshots and releases owned resources. Resources registered by an already-active lease while Close is waiting remain owned by the scope and are included in that cleanup pass.

`InvokeNativeAutomationDispatch` now acquires a scope-use lease before preparing native call resources and defers release across all setup, syscall, ByRef write-back, EXCEPINFO completion, and result-decoding paths.

Added platform-neutral regression tests for Close-vs-active-use, late resource registration during an active use, idempotent release, and rejecting new leases after Close begins.

Validation status: changes were committed, but no Go test or Windows/amd64 execution result has been obtained in this session. In particular, the native Invoke path still requires Windows CI validation.


## 2026-12-07 follow-up — lease race coverage

Added a multi-lease test proving cleanup remains deferred until the final active lease is released. Added a repeated BeginUse-vs-Close race test: if BeginUse wins, Close must wait for its release; if Close wins, BeginUse must reject the lease. Both outcomes assert exactly-once cleanup and a zero active-use count.

The race test waits for BeginUse's result before releasing a successful lease; it deliberately does not wait for Close before release, because that would deadlock by design when Close correctly waits for the lease.

Validation remains pending: no test execution result is available from this GitHub session.


## 2026-12-07 follow-up — observable close completion

Added `AutomationResourceScope.WaitForClose` for callers that need to wait for an in-flight scope close pass and observe that pass's cleanup error. The existing `Close` behavior remains nonblocking when another pass is active, preserving cleanup-callback reentrancy safety. Each pass now owns a distinct completion channel and immutable result, so a waiter observes the pass it joined even if a later retry starts.

Added tests for waiting on an active failing pass, observing the most recently completed result, and no-op behavior for an open or nil scope. Cleanup callbacks must not call `WaitForClose`; doing so would wait on their own active close pass.

Validation remains pending: this session has not run Go tests or Windows/amd64 COM tests.


## 2026-12-07 follow-up — multiple close observers and CI runner diagnosis

Added regression coverage for multiple goroutines waiting on one active scope close pass, and for observing a failed pass before a subsequent successful retry.

Investigated the repeated failed GitHub Actions runs through the Jobs API. Both Linux and Windows jobs report `runner_id: 0`, empty `steps`, and completion within approximately two seconds. The one-time formatting workflow showed the same runner state. This means the jobs failed before a runner started and before any checkout, formatting, compilation, or test command ran; these failures are infrastructure/runner-allocation failures, not evidence of a Go test failure. No Go test result is available yet.

A temporary formatting workflow was created while investigating and then removed; it is not part of the ongoing CI configuration.


## 2026-12-07 follow-up — scope close must not report an active leaf cleanup as success

Fixed a lifecycle edge case where an AutomationResource was being closed directly by another caller while its containing scope began closing. The resource's reentrancy-safe `Close` returns without waiting when a cleanup callback is already active. Previously the scope could interpret that nil return as success even though the resource was not done.

The scope now retains the unfinished resource and joins the exported `ErrAutomationResourceCleanupInProgress` sentinel into the close result. Callers can use `errors.Is` to distinguish this incomplete pass, wait for the independent resource owner, and retry scope close. Added a regression test for this sequence, including the observable `WaitForClose` result.

Validation remains pending until a GitHub Actions runner successfully starts and executes the Go test steps.


## 2026-12-07 follow-up — per-resource cleanup completion observation

Added AutomationResource.WaitForClose so callers that close an individual resource directly can observe completion and receive the cleanup error without polling. Each cleanup attempt now owns an immutable result record and completion channel. A waiter that attaches to a failed attempt continues to receive that attempt's error even if another caller starts and completes a retry before the waiter is scheduled.

The API follows the existing scope-level WaitForClose contract. Recursive cleanup callbacks must not wait on the resource they are currently releasing. Added tests for concurrent waiters, failure propagation, retry result isolation, idle resources, and nil receivers.

Validation is still pending: GitHub Actions jobs have repeatedly failed before runner assignment (runner_id 0, no steps), so no Go compilation or test execution has been observed.


## 2026-12-07 follow-up — detach completed resources from open scopes

AutomationResource now keeps a non-owning link to the scope that registered it. Successful early Close and Disown detach the resource from an open scope's registry, clearing the vacated slice slot so long-lived scopes do not retain completed resource objects. The resource mutex is released before acquiring the scope mutex; this avoids introducing a nested resource-to-scope lock hold while cleanup is in progress.

When a scope close pass is already active, detachment deliberately leaves its snapshot stable. A resource not yet being cleaned may still be disowned; the close pass subsequently observes it as already complete and skips its callback. A resource whose own cleanup callback has started still rejects Disown. Added tests for early-close/disown detachment, disown during an active scope close pass, and a 128-iteration race between scope Close and Disown.

Validation remains pending because Actions jobs continue to fail before runner assignment; the Go test suite has not executed in CI.


## 2026-12-07 follow-up — atomic resource ownership transfer

Added `AutomationResource.TransferTo` to move an active cleanup obligation directly between scopes without exposing or re-wrapping its cleanup callback. The operation serializes transfers and holds the resource plus participating scope locks while removing the old registration and adding the new one. Scope close only holds its scope mutex while changing/snapshotting scope state and releases it before touching resource locks, so it cannot form a lock cycle with the transfer path.

Transfers are rejected if the resource is done or closing, if the target scope has started closing, if the source scope has started closing, or if the resource is missing from its recorded source registry. An unscoped resource can be adopted by a scope; transferring to the current owner is an idempotent no-op. Added tests for source/target close races, unscoped adoption, same-scope transfer, exactly-once cleanup, and unchanged ownership after a rejected transfer.

Validation remains pending: no Go compiler or test runner has executed these changes in this session.


## 2026-12-07 follow-up — dependency-ordered resource cleanup

Added `AutomationResourceScope.OwnAfter`. A newly registered resource may declare existing resources in the same scope that must be successfully released before its own cleanup runs. Scope close now computes a stable topological cleanup order, using reverse registration order as the tie-breaker for otherwise eligible resources. This preserves the old default while allowing explicit lifetime constraints.

If a prerequisite cleanup fails or remains in progress, dependent cleanup callbacks are skipped and their resources remain pending for a later retry. Added exported dependency-pending and dependency-cycle sentinel errors. Dependency-bearing resources cannot be independently transferred or disowned, because doing so would invalidate the scope-local ordering guarantee. Tests cover ordering, prerequisite failure/retry, invalid dependencies, ownership-change rejection, and cycle detection.

Validation remains pending. The GitHub Actions runner allocation issue has not yet provided a Go test execution result for this change.


Follow-up edge-case review: `OwnAfter` rejects dependency registration once the scope has closed or entered its final close phase, and rejects references to prerequisites that are no longer registered. This avoids running a dependency-constrained cleanup immediately without being able to honor its ordering contract.
