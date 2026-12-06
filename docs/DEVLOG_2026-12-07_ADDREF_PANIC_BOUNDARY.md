# Development Log — 2026-12-07: Host AddRef Panic Boundary

## Scope

This increment hardens interpreter-side ownership snapshots for opaque Host/COM objects. It does not change the Office-kernel boundary or introduce Office-specific behavior into the VBA runtime.

## Implementation

- Added `cloneOwnedObjectReferencesSafely` in `internal/interpreter/host_member_ownership.go`.
- Convert a panic raised by a host-provided Automation reference clone (AddRef) into a contextual error.
- Applied the guarded clone at Host method result retention, Host Let/Set argument snapshots, and persistent ByRef/property l-value snapshots.
- Existing cleanup paths remain responsible for releasing already-created snapshots and retaining failed Release operations for later `EvaluationContext.Close` retries.

## Regression coverage added

- Direct AddRef panic conversion; borrowed input is not released by the failed clone.
- Host result clone panic; aliased raw result/argument cleanup is performed once.
- Setter multi-argument clone failure; earlier successful snapshots are released and callback is not invoked.
- ByRef l-value multi-argument clone failure; earlier snapshots are released and no partial l-value ownership is published.

## Commits

- `f0eb512` — contain host AddRef panics during ownership snapshots.
- `2ff116b` — guard indexed l-value AddRef snapshots.
- `fe589bf` — add Host ownership cleanup regression tests.
- `e2dac68` — cover partial ByRef snapshot cleanup on AddRef panic.

## Validation status

GitHub Actions run `47671822922` was created for `e2dac6806628eb1bc1e08565851094e26fb03b7d`. Both Go 1.23 Linux and Windows Automation jobs terminated immediately with `runner_id: 0`, empty step lists, and no runner name. This indicates the jobs did not reach a runner; it is not evidence that the Go tests passed or failed. The connector's job-log endpoint did not provide logs.

Local `gofmt`, `go test ./...`, `go test -race ./...`, and `go vet ./...` have not been executed in this environment. Treat the new tests as committed but not yet runtime-verified until a runner is available.

## Next work

1. Add direct tests for panic during a Release callback in the setter and l-value cleanup paths.
2. Audit interpreter-owned clone boundaries outside `host_member_ownership.go` and ensure Host callbacks cannot bypass the cleanup registry.
3. Verify repeated `EvaluationContext.Close` behavior when cleanup panics more than once.
4. Re-run Linux and Windows CI when GitHub runners are available.


## Follow-up: Release panic retry coverage

Commit `6ebce6` adds two more interpreter regression tests:

- Setter snapshot cleanup: a panic from a host object's Release hook is converted to a boundary error, retained in `pendingVariantCleanup`, and successfully retried by `EvaluationContext.Close`.
- Persistent ByRef/l-value cleanup: a Release panic during context teardown remains in `pendingLValueCleanup` and is retried by a subsequent `Close`.

The workflow for this commit (`47672019548`) again reports both Go 1.23 Linux and Windows Automation jobs as failed immediately, with no steps and no runner/log information. This is not a test result. Runtime validation remains blocked pending an available GitHub runner or a local Go test run.


## Follow-up: nested Variant clone rollback on AddRef panic

Commits `b3fad16`, `0b5fd87`, and `ed71391` extend the fix into the runtime clone transaction itself.

Previously, `CloneOwnedObjectReferences` rolled back acquired references when recursive cloning returned an error, but a panic from a later nested Host AddRef callback bypassed that rollback. It now defers transaction rollback while unwinding a panic, and rollback converts Release panics into cleanup errors so they do not interrupt attempts to release earlier acquired references.

A regression test builds a nested Variant tree where an initial object reference clones successfully and a later object inside a UDT field panics. It verifies the earlier acquired reference is released exactly once and the borrowed object whose AddRef panicked is not released.

Validation remains blocked: Actions run `47672267118` reports both Go 1.23 Linux and Windows Automation jobs failed with no steps and no logs. No local Go toolchain execution has been performed. The changes are committed but not yet runtime-verified.


## Follow-up: retain failed rollback releases for EvaluationContext.Close

Commits `34aa046`, `674729f`, `7cf833c`, `1706dfa`, `c6b188a`, `872868b`, `9425515`, `8d001fb`, and `1949579` extend nested clone rollback to cover a second failure during cleanup.

Runtime now exposes `PendingObjectReferenceCleanup` as a retry handle. If a Release hook panics while a failed clone transaction is rolling back previously acquired references, the failed leaves remain in that handle instead of being discarded. Successful leaves are detached from their close state, and retry operates on a stable copy of the pending slice so a retry cannot overwrite entries that have not yet been visited.

Interpreter clone boundaries register retry handles on the owning `EvaluationContext`. `EvaluationContext.Close()` retries these handles before ordinary temporary and persistent l-value cleanup. The Host member result, setter argument, and persistent l-value snapshot paths use the context-aware clone boundary.

Regression coverage:
- Runtime: a later nested AddRef panic plus a one-shot Release panic leaves a retryable cleanup handle; retry releases the acquired reference exactly once.
- Interpreter: the same failure combination is registered on the context and successfully retried by `EvaluationContext.Close()`.
- Existing nested Variant AddRef panic coverage now exercises the context-aware path.

Validation status: commits are present on `main`; Actions and local Go tests still need verification. Do not treat the changes as passing until a runner with usable logs or a local Go toolchain confirms them.


## Follow-up: synchronize shared cleanup state

Commits `7dc1fe6` and `3fdccf5` harden the Runtime ownership cleanup state against concurrent access.

- `objectReferenceCleanupState` now serializes pending-reference retention and draining. Multiple aliases that share one owning container cleanup state cannot concurrently mutate the pending slice.
- `PendingObjectReferenceCleanup` now serializes `Retry()` and `Error()`. Concurrent teardown/retry attempts on the same rollback handle cannot race while examining or replacing its pending slice.
- Per-object `objectReferenceCloseState` already serialized the actual release operation; the new locks cover the previously unprotected container and retry registries.
- Added concurrent regression tests with 32 workers for shared container cleanup draining and pending clone cleanup retries. Both assert that the underlying owned reference is released exactly once.

Scope note: this does not make `EvaluationContext` or arbitrary mutable `Variant` containers generally thread-safe. Context execution and container mutation still require external serialization; this change protects the shared ownership-cleanup bookkeeping and idempotent release path.

Validation: the source changes and tests are committed, but no local Go toolchain is available in this workflow. CI status must be checked separately; do not infer passing tests from commit creation.


## Concurrency follow-up: do not hold ownership locks across Host Release callbacks

Commits `58729a5`, `1403b9b`, and `cb063cd` refine the synchronization boundary after reviewing Host reentrancy.

The first synchronization pass serialized cleanup queues but held their mutexes while invoking external `Close`/lease-release callbacks. That could deadlock if a Host callback re-entered cleanup on the same ownership state. The implementation now:
- Marks an object leaf as closing under its mutex, invokes the Host release callback without the mutex held, then records success or makes the leaf retryable. Reentrant/concurrent attempts receive `ErrObjectReferenceReleaseInProgress`.
- Detaches a container's pending queue under lock, drains it outside the lock, and merges failed items back while preserving references retained concurrently.
- Uses a draining flag so concurrent/reentrant drains do not execute the same queue at once.
- Applies the same in-progress protocol to `PendingObjectReferenceCleanup.Retry()`; its mutex is not held while Host release code runs.
- Converts Release panics during a container drain into retryable cleanup errors rather than leaving the queue permanently marked as draining.

Tests now cover 32-way concurrent drains/retries and a Host Close callback that re-enters release on the same object without deadlocking.

Scope remains deliberately narrow: `EvaluationContext` execution and arbitrary mutable Variant/container operations are not declared thread-safe. These locks protect shared ownership state and release idempotency only.


A further alias-safety pass adds a container-level close guard. Two direct Variant copies share the same backing array/UDT map and cleanup state; allowing both to traverse and write the same child slots concurrently would still be a data race even though each leaf's Release was idempotent. Composite teardown now marks its shared cleanup state as closing before traversing children and rejects concurrent/reentrant teardown with `ErrObjectReferenceReleaseInProgress`. Ordinary pending-queue drains are coordinated with that close state, while the teardown owner uses a dedicated drain path. The guard is state-based and does not hold a mutex while calling Host code.

A blocking Host Release regression test verifies that a second close through a direct container alias is rejected while the first close is in flight, then succeeds as an idempotent no-op after the first close completes.


The final alias-safety pass also serializes array/UDT field mutation with cleanup and teardown. `SetArrayAt` and `SetField` acquire a shared-container mutation state for the full retain/replace/release transaction; a concurrent mutation or teardown receives `ErrObjectReferenceReleaseInProgress` before changing the container. The mutation owner uses a dedicated pending-cleanup drain path. Regression coverage blocks the first mutation inside a Host Release callback and verifies a second mutation is rejected without replacing the first result.


Validation note for the concurrency follow-up: Actions run `47673853230` (head `0e3ab3c`) completed with both Go 1.23 Linux and Windows Automation jobs marked failed, but the jobs endpoint returned no steps and the log download returned `BlobNotFound`. A Go 1.23.2 toolchain is present in the working container, but cloning the repository for local execution failed because the container could not resolve `github.com`. Therefore no local `go test` or `go test -race` result is available; this change set remains unverified by execution.


## ByRef activation-entry refresh

Commits `a748d1f`, `054501f`, `2942325`, `1cc8985`, `13d9c1c`, `a50a323`, and `9ab162f` address a parameter-evaluation ordering edge case.

VBA evaluates explicit arguments in source order. A ByRef argument denotes a storage location, not a frozen value snapshot. A later argument expression can call a function that mutates that same location before the callee activation frame is constructed. Previously, ByRef declaration validation could inspect the stale Variant captured when the earlier argument was first evaluated, even though the callee's bound cell would read the newer value.

At activation entry, direct ByRef storage cells are now refreshed before type/rank validation. Side-effect-free interpreter-owned proxy cells for array elements and UDT fields explicitly opt into refresh. Host Property Get and indexed-dispatch proxies do not opt in, avoiding an extra external getter invocation during argument binding. The original cell pointer remains the ByRef alias; no new temporary or ownership transfer is introduced.

Regression test `TestByRefDynamicArrayRefreshesAfterLaterArgumentSideEffect` covers a one-dimensional dynamic array passed as the first ByRef argument while evaluation of the second argument calls a ByRef function that Erases that same array. The callee accepts the now-unallocated array as a two-dimensional ByRef parameter, ReDims it to rank two, and writes a value. This verifies both source-order argument evaluation and activation-entry validation against the current storage state.

Validation: Actions run `47674287339` for commit `2942325` completed with both jobs failed, but GitHub returned no job steps or downloadable logs. Later commits in this batch have not yet produced a usable test result. No local test execution was possible because the repository is not available in the local container and outbound GitHub access previously failed. Treat the regression test and implementation as unverified until Go 1.23 tests can run.


## UDT dynamic-array field ByRef refresh regression

Commit `b701cc1` adds `TestByRefUDTArrayFieldRefreshesAfterLaterArgumentErasesIt`. This extends the activation-entry refresh scenario beyond a direct local array variable to a UDT field l-value proxy. The first argument binds `holder.Items` as a ByRef array; evaluation of the later argument calls a function that receives the same field ByRef and executes `Erase`. The target procedure then receives the now-unallocated field through its earlier ByRef binding, ReDims it to two dimensions, and writes through the field proxy. The test verifies the final value is 42.

This exercises the existing `refreshByRefValue` opt-in on UDT field cells and protects the distinction between a stable l-value identity and a value snapshot that can become stale during subsequent argument evaluation.

Validation: Actions run `47674773532` for commit `b701cc1` shows both Go 1.23 jobs failed; the jobs endpoint again returned no step details or logs. No local Go test result is available. This regression remains unverified until CI logs or a reproducible local run are available.


## Nested UDT-array-element field ByRef refresh regression

Commit `877da48` adds `TestByRefNestedUDTArrayElementFieldRefreshesAfterLaterArgumentErasesIt`. This exercises the composed l-value path `records(0).Items`: the array-element proxy owns the UDT record snapshot and the nested field proxy resolves the dynamic array stored inside it. The first call argument captures that field location; evaluation of the later argument Erases the same field through another ByRef call. The receiving procedure then ReDims the field to rank two and writes through the original alias.

This complements the direct UDT field regression by checking that activation-entry refresh remains effective across both proxy layers rather than only a single field proxy. The implementation intentionally keeps refresh opt-in on the local proxies and does not add rereads to host dispatch properties.

Validation: the preceding Actions run `47674832959` for the documentation-only follow-up commit still reported both Go 1.23 jobs failed with no step details or downloadable logs. This new regression has not yet been validated locally or by a usable CI run.
