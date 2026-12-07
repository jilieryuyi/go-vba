# 2026-12-08 — Retryable Automation value close failures

## Problem

`CloseOwnedAutomationValue` previously walked the Automation value recursively and called provider `Close` methods directly. A returned Release error was returned to the caller without retaining the callback for retry. A provider panic could also interrupt array traversal, preventing later owned references from being released.

This differed from the explicit Automation owner and clone rollback paths, which already use `AutomationResourceScope` to preserve failed cleanup obligations.

## Change

- Route direct Automation value teardown through `automationValueCleanupScope`.
- Let the resource scope execute every Release callback and retain callbacks that return errors or panic.
- Return `AutomationCloseError` when cleanup remains pending. It unwraps the original cleanup error and exposes `RetryCleanup`.
- Keep successfully released leaves discharged; retry touches only outstanding cleanup callbacks.
- Preserve the existing rule that ordinary Host objects and `VT_BYREF` targets are borrowed and are not released by this operation.

## Regression coverage

- `TestCloseOwnedAutomationValueRetainsReleaseErrorForRetry`: a failed Release is retained, retried, and not repeated after success.
- `TestCloseOwnedAutomationValueContinuesAfterReleasePanicAndRetries`: a Release panic does not prevent sibling cleanup; the panic cause remains discoverable and the failed callback is retryable.

## Verification

Production commits: `e7e4d3fbaf5b780d369e67e99b1a4840381a098e` (scope-based teardown) and `7d3c7ba93467ceffd4e2ba6817054f77827da42b` (remove superseded direct-release walker).

Test commit: `b02bd65414be96d453922fc8a78d906ed5f2b6af`.

No local Go command was run. Compilation, focused tests, race tests, vet, and Windows Automation behavior remain unverified. Do not treat the commits as passing test evidence.

## Follow-up audit — cyclic payload safety

- Replaced recursive `automationValueCleanupScope` traversal with an iterative depth-independent walk.
- Track slice backing-view identity (`pointer`, `length`, `capacity`) to stop self-referential or cyclic `[]AutomationValue` payloads from causing unbounded recursion or duplicate traversal.
- Preserve left-to-right resource registration, so the scope still releases in reverse acquisition order.
- Added `TestCloseOwnedAutomationValueHandlesCyclicArrayPayload`, which deliberately supplies a malformed self-referential nested Variant and verifies the owned COM wrapper is released exactly once. This teardown path intentionally remains defensive and does not require `Validate` to succeed first.
- Production commit: `486d508c4183355bc909dd18c9cfe5233fda0a9b`; regression commit: `588435e676f157aab75c8536d4b4e2b77947fe67`.


## Follow-up — iterative cycle-safe traversal (verified in source)

- The authoritative cleanup walker lives in `internal/runtime/automation_owned_value.go` (not `automation_value.go`). Replaced its recursive descent with an explicit work stack.
- Track `[]AutomationValue` slice backing-view identity by pointer, length, and capacity to stop self-referential nested Variant payloads and avoid registering the same view twice.
- Reverse-push array elements so the stack visits them left-to-right; resource registration order therefore remains stable and the scope still releases in reverse order.
- The existing regression `TestCloseOwnedAutomationValueHandlesCyclicArrayPayload` covers a malformed self-referential nested Variant and asserts its owned object is released exactly once.
- Production commit: `5fca88ce5303a615f561e9b602e73bcef5d2d4e3`.
- Important correction: earlier notes referred to commit `486d508c` as the iterative implementation, but that commit did not modify the authoritative walker. `5fca88ce` is the actual production change.
- No local Go execution; compile, gofmt, focused/full tests, race, vet, and Windows Automation remain unverified.

## Follow-up — transactional nested VT_BYREF conversion

- `AutomationValueToVariant` now creates one temporary `AutomationResourceScope` for the entire conversion tree.
- Every independently-owned `VT_BYREF` snapshot is registered immediately after its reference cell is read. If a later nested array element fails conversion, the transaction closes all earlier snapshots in reverse acquisition order.
- On full success, the snapshot resources are atomically disowned from the temporary scope and ownership transfers to the returned Variant; callers continue to release them through `CloseAutomationVariantObjects`.
- Cleanup callbacks use `closeAutomationReferenceSnapshot`, preserving the reference cell's retry queue if native Release fails.
- Added `TestAutomationValueToVariantRollsBackEarlierNestedByRefSnapshotsOnLaterFailure` and `TestAutomationValueToVariantTransfersNestedByRefSnapshotsOnSuccess`.
- Commits: implementation `b0edba4cc280dd9d56dec0b50b70e190c54361fd`; tests `8ad28f3793b90e7ea4fb8c7b1ce16d16dc1b8a57`.
- No local Go execution; compile, gofmt, focused/full tests, race, vet, and Windows Automation remain unverified.

- Added `TestAutomationValueToVariantRetainsNestedByRefRollbackFailure`: a later array conversion error triggers rollback, the nested snapshot Release fails once, the originating reference cell retains the obligation, and `RetryCleanup` succeeds without repeating completed releases.
- Test commit: `42298b2e522c0ee18b5c0e9c5cd6b9afd6b39fde`.

- Refined the rollback-retry regression so the validation-time snapshot Release succeeds and the subsequent conversion-time snapshot Release fails. This proves the new conversion transaction—not only pre-conversion validation—retains and retries the exact failed snapshot obligation. Test commit: `423839d7d8ed1fd786d5c7533b746a3bebb18efd`.

## CI status

- Actions runs `47880302586` and `47880342351` both report failure for the Go 1.23 and Windows native Automation jobs.
- Job step summaries are empty, job log URLs are unavailable, log downloads return `BlobNotFound`, and no artifacts are published. The failure cause cannot be classified from available metadata.
- No local Go execution is available. Do not treat this as a passing verification or attribute the CI failure to this change without logs.

## Follow-up — provider panic during conversion

- Added `AutomationValueConversionPanicError` and a panic boundary around the full `AutomationValueToVariant` transaction. If a provider reference callback panics after earlier ByRef snapshots have been acquired, the conversion now returns a typed error and rolls back all snapshots already registered with the scope.
- Added `TestAutomationValueToVariantRecoversProviderPanicAndRollsBackSnapshots`, using a second reference that panics on its conversion-time read after the first ByRef snapshot has been acquired.
- Commits: panic-safe conversion `9fe0dd14d830816355a68313df100edbe5359050`; regression `694a034bd0b461af6b6122ff5e01e384c815954c`.
- The new regression commit currently has no workflow run or combined status reported by GitHub. Earlier related runs remain failed with unavailable step logs; no Go tests are verified.

## Follow-up — panic-safe and reentrant native VARIANT teardown

- Wrapped single and contiguous-buffer `VariantClear` calls in `runNativeAutomationCallback`. A panic is converted to a retryable cleanup error; a failed element remains initialized, and buffer cleanup continues with later elements.
- Removed the object mutex from around native `VariantClear` callbacks. `closing` state now reserves the object while callbacks execute, so reentrant cleanup returns `ErrAutomationResourceCleanupInProgress` instead of deadlocking. Concurrent cleanup can retry after the active pass completes.
- Added Windows amd64 tests for single-value panic retry, buffer sibling continuation and retry, and reentrant calls. Updated `TestNativeAutomationVariantArgBufferClearSerializesWithScopeClose` to assert the explicit in-progress result and then retry scope cleanup.
- Commits: production `70a1b523`, reentrancy state `082dd16a`; tests `36011b25`, `9c08c571`, concurrency expectation `d5f2f409`.
- GitHub Actions runs `47881491428`, `47881550110`, `47881684613`, `47881882787`, and `47881981318` all report failures in both Windows native Automation and Go 1.23 test jobs. Job metadata has no step summaries or log URLs; log download remains unavailable. No Go test result can be claimed.

## Follow-up — SAFEARRAY destroy and element-insertion panic recovery

- Added `TestNativeAutomationSafeArrayCloseRetainsOwnershipAfterDestroyPanic`: a panicking `SafeArrayDestroy` callback returns `NativeAutomationCallbackPanicError`, leaves the descriptor pointer and retry obligation intact, and a later `Close` completes exactly once.
- Added `TestBuildNativeAutomationSafeArrayPutPanicCleansTemporaryAndRetainsArrayForScope`: a panicking `SafeArrayPutElement` is contained, the temporary element VARIANT is cleared, and the parent SAFEARRAY remains owned by the resource scope until scope cleanup destroys it.
- Test commit: `ddd622bae117a46789aa7fbba3a718715cce4a1c`.
- Windows amd64 tests are not executed in this environment. The latest known Actions runner issue remains unresolved; these regression tests are committed but unverified.

## Follow-up — serialize deferred SAFEARRAY element cleanup retries

- Found a concurrency gap in `retryVariantCleanups`: it detached the pending-scope queue before running callbacks, so a concurrent retry could observe an empty queue and report success while another goroutine was still releasing temporary VARIANT resources. A cleanup retained during an active retry could also remain queued after the active pass returned success.
- Added `cleanupRetrying` serialization. Concurrent retry attempts now return `ErrAutomationResourceCleanupInProgress`; the active retry drains scopes retained during its pass before reporting success, and failed scopes remain queued in their original cleanup order.
- Added `TestNativeAutomationSafeArraySerializesConcurrentTemporaryVariantRetries`, covering concurrent retry rejection, a late-arriving cleanup obligation, complete draining, and idempotence.
- Commits: implementation `23dde082198d293d29ff5fe87ccae9feb5ce01dd`; regression `cedc5f8215539243cfd3f7837e31a9ce386c6331`.
- Tests remain unexecuted pending a working Windows runner; no pass is claimed.

## Follow-up — SAFEARRAY bounds reads and Len descriptor pinning

- `Len` previously held `closeMu` while calling native SAFEARRAY dimension/bounds APIs. It now increments the same descriptor read pin used by element reads, releases the mutex before native calls, and drops the pin through `releaseRead`; a reentrant `Close` is deferred until the read finishes rather than deadlocking.
- `SafeArrayGetDim`, `SafeArrayGetLBound`, and `SafeArrayGetUBound` are now individually wrapped with `runNativeAutomationCallback`, so a panic from a native-call seam becomes a typed callback error instead of escaping the runtime.
- Dimension count is validated against SAFEARRAY's `USHORT cDims` ABI limit before allocation/iteration.
- Added tests for Len panic cleanup, reentrant Close during Len, over-limit dimension count, and panic recovery from all three bounds callbacks.
- Commits: implementation `1383418f`, ABI guard `2e5e9507`; tests `94644e36`, `6a833edf`, `7c2c7497`.
- Windows tests remain unexecuted while GitHub Actions jobs fail before runner assignment; no passing result is claimed.

## Follow-up — keep parent SAFEARRAY pinned through panicked element cleanup

- Found an ordering hazard in `ElementWithScope`: after a `SafeArrayGetElement` callback panic it released the descriptor read pin before clearing the indeterminate/partially written output VARIANT. If COM re-entered `Close` during the native read, the final reader could destroy the parent SAFEARRAY before the temporary VARIANT was cleared.
- Reordered the panic path: register and attempt temporary VARIANT cleanup while the parent read pin is still held; retain the cleanup scope on failure; only then call `releaseRead`. A deferred parent close therefore retries the temporary cleanup before `SafeArrayDestroy`.
- Added `TestNativeAutomationSafeArrayPanickedElementClearsBeforeDeferredDestroy`, which injects reentrant Close, partial output, a first VariantClear failure, and verifies the successful retry occurs before parent destruction.
- Commits: implementation `e1775f80`; regression test `b7dea41c`.
- Windows tests remain unexecuted until a runner is available. This change is committed but not verified by execution.

## Follow-up — keep successful GetElement copies owned before releasing the read pin

- A second edge case remained after the panic-path ordering fix: successful `SafeArrayGetElement` copied a VARIANT, then `releaseRead` could finish a reentrant parent `Close` and return a `SafeArrayDestroy` error. The previous early return on that error abandoned the copied VARIANT before it had been registered for cleanup.
- Changed the success path to register the temporary VARIANT with its cleanup scope, decode it, and close a local scope before releasing the parent read pin. Any deferred parent-destroy error is now joined with decode/temporary cleanup errors rather than bypassing cleanup.
- Added `TestNativeAutomationSafeArrayElementClearsTemporaryBeforeDeferredDestroyFailure`, covering reentrant Close, successful copied scalar, first parent destroy failure, and successful retry without a second VariantClear.
- Commits: implementation `0ee09df7`; regression test `86b4ac2a`.
- This is committed but not yet executed; Windows CI runner assignment remains unavailable.

## Follow-up — preserve failed temporary cleanup in the durable decode scope

- Found that `automationValueFromNativeSafeArray` creates a short-lived `NativeAutomationSafeArray` wrapper around a borrowed descriptor. On a `SafeArrayGetElement` panic followed by a failed `VariantClear`, `ElementWithScope` previously retained the retry scope on that short-lived wrapper. Once decode returned, the caller could not reach that pending cleanup.
- Changed the panic path: when a caller scope exists, register `cleanupScope.Close` in that durable scope; only direct element reads without a caller scope retain cleanup on the array wrapper.
- Added `TestNativeAutomationSafeArrayDecodeRetainsPanickedElementCleanupInCallerScope`, covering partial output, callback panic, first VariantClear failure, retry from caller scope, and idempotent second close.
- Commits: implementation `73e3ef6f`; regression test `e14bea8c`.
- Tests are committed but not executed; Windows CI runner assignment remains unavailable.

## Follow-up — lease the complete borrowed SAFEARRAY decode

- The previous pin protected one SafeArrayGetElement call, but not the gaps between elements. The source SAFEARRAY is borrowed from a scope-owned VARIANT; a concurrent scope.Close() could therefore clear that VARIANT between element reads.
- automationValueFromNativeSafeArray now acquires scope.BeginUse() before reading descriptor bounds and holds it until all elements have been copied, decoded, validated, and cleanup callbacks registered.
- ElementWithScope also acquires a lease for standalone callers. The bulk decoder uses an internal path without nested per-element lease acquisition because its outer lease already protects the whole traversal; this also permits it to continue across elements after Close has begun.
- Added TestNativeAutomationSafeArrayDecodeHoldsScopeLeaseAcrossAllElements. It blocks the first element read, starts scope closure, confirms neither the source VARIANT nor temporary elements are cleared, then lets the decoder complete both elements and verifies cleanup proceeds afterward.
- Commits: 5e4399bd, ecb53e52, 268385bb, a8da7900, 6c4a19a4, b12e9bd4, b71f9f76, 8f97cb39.
- Tests are committed but not executed in this environment; verify Windows CI when a runner is available.
## Verification update

- Latest commit under review: `b3fc5db1b6bcf6b3b4d051bc728b4b53364faa8d`.
- Actions run `47887330697` failed before execution. Both Go 1.23 and Windows native Automation jobs report `runner_id: 0`, no runner name, and empty step lists; this is still an infrastructure/runner allocation failure, not a source test result.
- A follow-up test fixture correction was committed as `b3fc5db1`; no Windows test has yet been executed.