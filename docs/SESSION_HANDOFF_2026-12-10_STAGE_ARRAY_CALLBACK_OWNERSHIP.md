# 2026-12-10 — StageArray callback-scoped native ownership

## Implementation

- `publicHostArgumentTransactionAdapter.StageArray` now clones the staged array with `runtime.CloneOwnedObjectReferences` before invoking the Host callback. The callback sees an isolated value tree and independent native object-reference leases; ordinary Host object identity remains unchanged.
- The array declaration's `ElementDefault` is also cloned with owned references and passed through the callback metadata without stripping its lease.
- Both callback snapshots are released after the synchronous callback, including callback errors and recovered panics. Ownership is not transferred to the transaction; a transaction retaining data after return must acquire its own references.
- If callback-snapshot release fails, the adapter retains the exact Variant snapshot. `Close` retries outstanding releases before closing the Host transaction. Successful sibling releases remain marked and are not repeated.
- Pending cleanup is retained in acquisition order and retried in reverse order.

## Regression coverage added

- Success, StageArray error, and StageArray panic all observe the additional native lease during the callback and release it after callback completion.
- The original source array remains independently owned and is released separately.
- An injected one-time native Release failure is returned from StageArray, retained by the adapter, and successfully retried during Close without losing the source lease.

## Commits

- `4d78fa26` — retain native references during StageArray callback.
- `e6543af4` — cover callback success/error/panic lifetime.
- `8e592008` — retain failed callback-snapshot cleanup for Close retry.
- `da44c62e` — verify retryable native Release cleanup.
- `60f9e672` — retain array metadata ElementDefault during callback.
- `e3932a74` — preserve reverse acquisition order for cleanup retry.

## Verification status

GitHub Actions run `48453481252` for `e3932a74` completed with failure before runner allocation. Both Go 1.23 jobs report `runner_id=0` and zero steps. Therefore compilation, focused tests, full tests, race detection, vet, and Windows Automation remain unverified. Do not claim the new tests passed.

## Next work

1. Add coverage for native object references inside UDT fields and nested array values passed through StageArray.
2. Add cleanup-panic injection for the adapter-owned callback snapshot and verify the retained cleanup obligation survives panic unwinding.
3. Add a Host transaction fixture that independently retains the staged callback value, then prove its retained lease survives callback return and is released by transaction Rollback/Close.
4. Review concurrency between StageArray and Close; either enforce sequential lifecycle at the adapter or synchronize pending cleanup and terminal state.
5. Once a runner is available, run focused tests, `go test ./...`, `go test -race ./...`, and `go vet ./...` under Go 1.23, then Windows native Automation.
## Follow-up coverage added

After the initial callback-lifetime implementation, the adapter tests now additionally cover:

- Native object references nested inside UDT fields in an array element. The callback sees the same object identity while the independent snapshot lease is active; the callback and source leases are released separately.
- A native object reference stored in `ArrayArgumentMetadata.ElementDefault`. The callback receives a metadata default whose native reference is independently retained and released.
- A transaction implementation that deliberately retains its own `CloneOwnedObjectReferences` snapshot during StageArray. The transaction-owned lease remains active after the callback snapshot and interpreter source are released, then is released by transaction Close.

Follow-up commits:

- `55a77448` — UDT field object ownership regression.
- `68543361` — metadata ElementDefault object ownership regression.
- `28278380` — transaction-owned staged snapshot lifetime regression.

Actions runs `48453812097`, `48453846583`, and `48453938096` still fail before runner allocation (`runner_id=0`, zero steps) for both Go 1.23 and Windows Automation. Compilation and test execution remain unverified.
## Adapter transaction lifecycle barrier

Added a terminal lifecycle barrier to `publicHostArgumentTransactionAdapter`:

- Read, Stage, ReadArray, StageArray, Commit, and Rollback register as active operations before touching the underlying Host transaction and deregister on return.
- Close marks the adapter terminal to new operations, waits for all active callbacks/operations to finish, and only then retries callback-snapshot cleanup.
- The underlying Host transaction is not closed while callback-snapshot cleanup still fails. A later Close call retries cleanup and then retries the Host Close callback.
- Concurrent Close calls are rejected while one Close is in progress. A successful Close is idempotent.
- A failed Close leaves the adapter terminal (no new operations) but permits a later Close retry.

Regression coverage added:

- A blocked StageArray callback prevents underlying Close from running; Close proceeds after the callback exits, and new operations are rejected after Close is requested.
- A failing callback-snapshot release prevents underlying Host Close; a later Close retry completes cleanup before closing the Host transaction.

Commits:

- `4822aace` — transaction operation/Close lifecycle barrier.
- `c2bd31d5` — concurrent StageArray/Close barrier regression.
- `971ed6ff` — cleanup-before-underlying-Close retry regression.

Validation note: GitHub Actions has repeatedly failed before runner allocation. No Go test, race, vet, or Windows Automation result is claimed until jobs execute.
## Release-panic safety at the public Host adapter boundary

`CloseOwnedObjectReferences` intentionally propagates a native Release panic after restoring the Runtime cleanup state. The public Host transaction adapter now adds a panic-to-error boundary for StageArray callback snapshots and pending snapshot retries:

- A Release panic becomes a contextual cleanup error rather than escaping the Host adapter.
- The snapshot remains in `pendingStageCleanup` and can be retried by a later Close.
- Pending cleanup is not detached permanently by a panic during retry.
- Underlying Host transaction Close remains blocked until callback-snapshot cleanup succeeds.

Regression coverage injects one native Release panic, verifies StageArray reports the failure and retains the cleanup item, then verifies Close retries successfully and the source lease remains independently owned.

Commits:

- `0f1ffb2c` — panic-safe callback snapshot release and retry.
- `0c07d6d3` — regression for Release panic followed by successful Close retry.

CI remains runner-allocation blocked; no test execution result is claimed.
## Host transaction Close callback failure and concurrency coverage

Added regression tests for the adapter's terminal Close state when the underlying Host transaction Close callback itself fails:

- A returned Close error leaves the adapter terminal to new operations and allows a later Close retry.
- A panic from the Host Close callback is recovered as a contextual callback error; a later Close retry can complete.
- Once Close succeeds, subsequent Close calls are idempotent and do not invoke the Host callback again.
- A second concurrent Close while the first Host Close callback is blocked is rejected; it does not invoke the underlying callback a second time.

Commit:
- `e9c84d3d` — Host Close error, panic, retry, idempotency, and concurrent-Close regression tests.

These tests are committed but not yet executed. GitHub Actions runner allocation remains the outstanding verification blocker.

## ReadArray metadata-default ownership

A further ownership audit found that ReadArray already retained native references in the returned array elements, but returned array metadata through a plain Clone. Since `ElementDefault` is itself a Variant and may carry a native object reference, the metadata could outlive the Host callback without an independent native lease.

The adapter now independently calls `CloneOwnedObjectReferences` for the converted metadata default and returns that owned Variant alongside the owned array snapshot. If metadata-default cloning fails after the array snapshot was cloned, the adapter releases the snapshot; if that cleanup also fails or panics, it records the snapshot in the same pending cleanup queue used by StageArray and returns both errors.

Regression coverage verifies that ReadArray preserves the metadata-default object's identity, retains it independently, and releases it when the caller closes the returned metadata default.

Commits:
- `865b3183` — independently retain ReadArray metadata-default references.
- `6615e97a` — ReadArray metadata-default ownership regression test.

The new regression test is committed but not yet executed.

## Scalar transaction Read/Stage ownership parity

A follow-up audit found the same semantic-clone ownership gap in scalar transaction operations:

- `Read` returned `value.inner.Clone()`, which strips native object leases. It now returns an independent `CloneOwnedObjectReferences` snapshot, matching `ReadArray`.
- `Stage` passed a semantic clone to the Host callback. It now creates an independently owned callback-scoped snapshot, invokes the callback, then releases that snapshot. Failed/panicking callback cleanup is retained in the adapter's pending cleanup queue and retried during Close. Hosts retaining the value beyond the callback must acquire their own lease, matching StageArray's contract.

Regression tests cover scalar Read's independent native lease and scalar Stage's callback-only lease lifetime.

Commits:
- `f64d3204` — scalar Read native lease retention.
- `abe83e93` — scalar Read ownership regression test.
- `17df1b29` — scalar Stage callback-scoped native lease.
- `9a1e4946` — scalar Stage ownership regression test.

These commits have not yet been validated by an executing CI runner. Review of the broader non-transactional public Host reference adapters (including versioned Read) remains outstanding.

Additional scalar Stage coverage:
- `729a1fe5` verifies the callback-scoped native snapshot is released after both a returned callback error and a recovered callback panic; the caller's original lease remains independently owned.

## Scalar Stage cleanup retry parity

Added a retryable native-reference lease fixture and a regression test for the scalar callback snapshot. The test injects two consecutive release failures: the immediate post-callback cleanup fails, the first Adapter Close retries and fails again, and the second Close succeeds. It asserts that the underlying Host transaction is not closed until the pending native lease is successfully released, and that the caller's source lease remains independently owned.

Commit:
- `cfa7c441` — verify scalar Stage cleanup retries gate Host transaction Close.

The regression test is committed but has not yet run in CI.

## Scalar Stage implementation reconciliation

A source re-read after the scalar cleanup retry test exposed that the earlier scalar Stage implementation edit had not persisted in the repository file, even though the regression test and handoff entry had been committed. This was corrected in a dedicated implementation commit:

- `efff113c` — Scalar Stage now clones native object references into an independent callback-scoped snapshot, invokes the Host callback with that snapshot, and releases it afterward. Cleanup errors are retained for Adapter Close retry; callback errors and panics still flow through the callback wrapper, with cleanup errors joined.

The implementation is now present in `host_argument.go`. CI execution is still required to validate the complete sequence.
