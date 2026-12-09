# Environment clone cleanup diagnostics regressions — 2026-12-10

## Changes

Added two regressions to `internal/interpreter/environment_reentrant_clone_cleanup_test.go`:

- `TestEnvironmentCloneCleanupDiagnosticsIncludeDetachedReentrantRetry` verifies that a Host cleanup callback can re-enter Environment diagnostics while the retry queue is detached, and that the retained handle remains visible as one pending, retrying handle. After successful cleanup, all diagnostic counters return to zero.
- `TestEnvironmentCloneCleanupDiagnosticsIncludeOwnedCellOutsideOrder` verifies that Environment diagnostics include an owned Variable cell reachable through the values map even when it is absent from declaration order. The snapshot must not invoke Host cleanup.

These tests exercise the retained-handle sets as the source of truth and protect against diagnostics that accidentally inspect only the mutable retry queues or declaration-order slice.

## Validation

Committed as `7917fce82e82d1f804509d0403eca59fd0087684`.

No local Go test, race test, or gofmt execution is claimed. GitHub Actions did not yet return a workflow run for this push. Validate on Go 1.23:

```sh
gofmt -w internal/interpreter/environment_reentrant_clone_cleanup_test.go
go test ./internal/interpreter -run 'TestEnvironmentCloneCleanupDiagnostics' -count=50
go test -race ./internal/interpreter -run 'Environment.*CloneCleanup|CloneCleanup.*Environment' -count=30
go test ./...
go vet ./...
```

## Next

Continue with ownership integration rather than expanding counters: verify that Environment.Close retries pending handles retained by owned Variable cells discovered through the values map, and that the same handle is not retried twice when it is also present in the Environment-level retained set. Preserve the existing ownership rules; do not treat diagnostic visibility as permission to take ownership or release resources from a non-owning alias.


## Ownership follow-up

Extended `environment_reentrant_clone_cleanup_test.go` with
`TestEnvironmentCloseDeduplicatesCloneCleanupSharedWithOwnedVariable`.

The regression deliberately places the same pending cleanup handle in both
the owning Variable cell and the Environment-level queue. Environment.Close
must drain the Variable-owned obligation first; the Environment-level pass
must then observe the already-completed handle and remove its retained marker
without invoking Host cleanup a second time. The expected Host callback count
is exactly two overall: the initial failed rollback plus one successful retry.

The test commit sequence is:
- `09fc396fe46deaf79580e04c4e0188191c169b14` (initial assertion draft)
- `afe1a0a4f4cbd3f959f26fd388d8063eb770917a` (corrected to assert the extracted pending handle)

No local execution or passing CI result is claimed. Run the focused Environment
cleanup tests and race suite before treating the regression as verified.


## Panic-safe Variable cleanup retry

Added `TestEnvironmentCloseRetainsVariableCloneCleanupAfterReleasePanic` to exercise the full Environment teardown path. A pending clone rollback first fails during transaction construction, then panics when Environment.Close retries it through the owning Variable, then succeeds on the next Environment.Close. The test asserts that the same handle and deduplication marker survive the panic, the Environment is not marked close-complete, and the successful retry removes the marker. The expected Host callback count is exactly three: initial failure, panic, successful retry.

Test commit: `9cf869ab43a9e74616ebebf6d402f455ea7886c6`. No local Go test or race-test result is claimed; the push workflow lookup had not returned a run at the time of inspection. Run gofmt, the focused test repeatedly, the interpreter race suite, and `go test ./...` on Go 1.23.


## Multi-reference retry interrupted by Host panic

Added `TestPendingObjectReferenceCleanupRetryPanicPreservesMultiReferenceProgress` in `internal/runtime/pending_object_reference_cleanup_panic_test.go`. The test creates a single rollback handle containing four independently leased object references. The initial rollback fails for all four; on retry, the most recently acquired lease releases successfully, the next lease panics, and two earlier leases have not yet been visited. It then verifies the handle exits retrying state, a subsequent retry completes, the already released leaf does not invoke Host Close a second time, and all remaining leases are released exactly once successfully.

The test deliberately validates the current implementation's batch restoration semantics: the handle's pending count remains four after panic because the detached batch is restored wholesale, while per-leaf close state prevents duplicate Host Release calls for the leaf that completed before the panic. A future optimization may prune completed leaves from the handle, but must preserve acquisition order and panic recovery semantics.

Test commit: `9341dfda35e6d83ce6c8d80c2b4c4287fb7009fe`; formatting follow-up: `ef1bbd5fd891add4acc740da555b60649884fabf`. No local Go test, race test, or passing CI run is claimed; workflow lookup had not returned a run at inspection time.


## Nested-array cleanup retry panic coverage

Added `TestPendingObjectReferenceCleanupRetryPanicPreservesNestedArrayProgress` to exercise rollback through a two-level Variant Array tree. The tree contains four independently leased object references; the final retain returns a partial lease plus an error, initial rollback fails for every lease, and a later retry panics partway through reverse-acquisition cleanup. The test verifies the pending handle can be retried to completion and that per-leaf close state prevents duplicate Host callbacks for references released before the panic.

Commit: `25dea4db7b409da0e1467d1d5f26ee046f5c26e4`. The test is committed but has not been run locally; CI status is checked separately.


## UDT field and nested-array cleanup retry panic coverage

Added `TestPendingObjectReferenceCleanupRetryPanicPreservesUDTFieldProgress`. The test builds a typed UDT with deterministic field names, an Array nested in one field, and five independently leased references. The last field returns a partial lease plus a retain error; rollback then fails for every acquired reference. During retry, descending UDT field traversal and reverse Array element traversal release several references before a middle leaf panics. A subsequent retry must complete without invoking Host Close again for any leaf already released before the panic.

This covers the combined UDT/Array ownership graph and exercises the ordering contract implemented by ascending-name UDT acquisition and descending-name teardown. Commit: `5f710a06a855bf6dfbc30ecb5a09cc43d287e4f8`. No local test result is claimed.


## Retain callback panic preserves rollback cleanup

Added `TestCloneOwnedObjectReferencesRetainPanicPreservesRollbackCleanup`. The fixture first acquires an owned object-reference lease, then invokes a second owner's `RetainObjectReference` callback which panics. The first lease's rollback Release is injected to fail once. The test asserts that the original retain panic remains observable as an error, `errors.As` can still find the `PendingObjectReferenceCleanup` joined from rollback, the pending handle remains retryable, and the next Retry releases the lease exactly once successfully.

This verifies the panic boundary around clone acquisition and the rollback handoff when cleanup itself cannot finish. Commit: `323b413a9a52e1b3bb1c8701242d9b7a03062794`. No local test result is claimed.


## Nested UDT Retain panic and Automation clone panic

Added two regressions in `internal/runtime/pending_object_reference_cleanup_panic_test.go`:

- `TestCloneOwnedObjectReferencesNestedUDTRetainPanicPreservesRollback` injects a Retain panic below an Array nested in a typed UDT. Leases acquired in both the outer and nested records fail their first rollback Release; the propagated panic remains inspectable with `errors.As`, and a later cleanup Retry releases both.
- `TestCloneOwnedObjectReferencesAutomationClonePanicRollsBackEarlierLeases` injects a panic from `CloneAutomationObjectReference` after an earlier ObjectReferenceOwner lease was acquired. It verifies the earlier lease is transferred to retryable pending cleanup instead of being lost.

These tests cover panic boundaries for both supported host ownership protocols: explicit leases and legacy Automation clone callbacks. Commit: `7dade8223a7d1291190e695ae0a6e598c21d2de8`. No local test result is claimed.


## Partial Automation clone return and rollback Close failure/panic

Added two regressions for the legacy `CloneAutomationObjectReference() (Object, error)` protocol:

- `TestCloneOwnedObjectReferencesPartialAutomationCloneErrorRetainsFailedClose` returns a non-nil owned clone together with an error, then makes the clone's first `Close` fail. The test verifies the partially acquired clone is registered for cleanup and a later Retry closes it successfully.
- `TestCloneOwnedObjectReferencesPartialAutomationCloneClosePanicRemainsRetryable` uses the same partial-return contract but panics during rollback `Close`. The rollback recovery boundary must convert that panic into cleanup diagnostics while preserving the clone in `PendingObjectReferenceCleanup` for a later successful Retry.

This closes the main partial-result gap for the Automation clone protocol: a non-nil object returned with an error is treated as an acquired resource, not discarded. Commit: `3082283e1cf2d3a539d5121404a14358ed940783`. No local test result is claimed.
