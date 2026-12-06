# Development Log: Concurrent Owned Object Release

Date: 2026-12-06

## Change

Added `internal/runtime/udt_object_cleanup_concurrency_test.go` to exercise two independent callers closing value-copies of the same owned Variant leaf concurrently.

The fixture blocks inside its Release callback so the calls overlap. The test verifies that the per-leaf mutex/state allows exactly one Release callback, both callers complete successfully, and the second caller observes the completed close rather than releasing the same native reference again.

This validates the concurrency guarantee introduced by `objectReferenceCloseState`; it does not claim that arbitrary Variant/container mutation is generally thread-safe.

## Validation

The regression is committed, but no Go runner execution is confirmed. Verify with:

```sh
gofmt -w internal/runtime/udt_object_cleanup_concurrency_test.go
go test ./internal/runtime -run '^TestCloseOwnedObjectReferencesSerializesConcurrentLeafRelease$' -count=1
go test -race ./internal/runtime -run '^TestCloseOwnedObjectReferencesSerializesConcurrentLeafRelease$' -count=1
go test ./...
go test -race ./...
go vet ./...
```

## Architecture

GoVBA remains an independent VBA language runtime. Office document-model functionality remains in the user's existing Go Office kernel and is intended to connect through a future Host Adapter.
