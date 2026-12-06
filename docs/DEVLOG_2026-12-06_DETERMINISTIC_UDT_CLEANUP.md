# Development Log: Deterministic UDT Object-Reference Teardown

Date: 2026-12-06

## Finding

Runtime source review found that array object references were released in reverse element order, while UDT fields were released by ranging over a Go map. Go intentionally randomizes map iteration order, so releasing the same UDT could invoke host/COM Release callbacks in a different order across executions.

## Change

- `internal/runtime/variant.go`: UDT teardown now sorts field names and releases them in descending lexical order. Successfully released fields are written back into the UDT copy; failed fields retain ownership metadata for retry.
- `internal/runtime/udt_object_cleanup_order_test.go`: adds a regression with three independently owned object fields and asserts stable reverse-sorted cleanup order.

This makes UDT cleanup deterministic without changing field lookup, assignment, declaration identity, or Office-host coupling.

## Validation

The code and regression are committed, but no Go runner has executed them in this session. Verify with:

```sh
gofmt -w internal/runtime/variant.go internal/runtime/udt_object_cleanup_order_test.go
go test ./internal/runtime -run '^TestCloseOwnedObjectReferencesUsesDeterministicReverseUDTFieldOrder$' -count=1
go test ./...
go test -race ./...
go vet ./...
```

## Architecture

GoVBA remains an independent VBA language runtime. Office document-model functionality remains the responsibility of the user's existing Go Office kernel and will be connected through a future Host Adapter.
