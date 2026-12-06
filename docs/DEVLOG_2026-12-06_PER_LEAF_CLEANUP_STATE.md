# Development Log: Per-Leaf Owned Reference Cleanup State

Date: 2026-12-06

## Finding

The public `CloseOwnedObjectReferences(Variant)` API accepts a Variant by value. Cleanup recursively works on local copies of nested Variant structs. Container cleanup state already preserved replaced values, but a directly owned object leaf had no shared success/failure state. If one leaf failed during a tree close, a later close could retry already-released siblings; in some value-copy paths the failed leaf's local ownership flag could also be lost.

## Change

- Added a mutex-protected `objectReferenceCloseState` shared by copies of each owned object leaf.
- Every object leaf acquired by `CloneOwnedObjectReferences` receives its own close state, for both retained leases and cloned Automation wrappers.
- A successful close is recorded exactly once. A failed close leaves the state open, allowing a later call to retry that leaf.
- Added `TestCloseOwnedObjectReferencesRetriesOnlyFailedUDTLeaves`: first close injects one failure, confirms its sibling is released, second close retries only the failed leaf, and third close is idempotent.

The state is intentionally discarded by ordinary `Variant.Clone`, preserving the existing distinction between an owning value and a borrowed language-level clone.

## Validation

The source and regression are committed. No Go test runner execution is confirmed in this session. Verify with:

```sh
gofmt -w internal/runtime/variant.go internal/runtime/udt_object_cleanup_retry_test.go
go test ./internal/runtime -run '^TestCloseOwnedObjectReferences(RetriesOnlyFailedUDTLeaves|UsesDeterministicReverseUDTFieldOrder)$' -count=1
go test ./...
go test -race ./...
go vet ./...
```

## Architecture

GoVBA remains an independent VBA language runtime. Office document-model functionality remains in the user's existing Go Office kernel and is intended to connect through a future Host Adapter.
