# Development Log: Property Get Variant Array Object Ownership

Date: 2026-12-06

## Scope

Extend Property Get return ownership coverage from a single Object value to a Variant containing an allocated array with nested object references.

## Change

Added `internal/interpreter/property_get_variant_array_object_ownership_test.go`.

`TestPropertyGetVariantArrayTransfersNestedObjectOwnership` creates a class with a Variant-backed array Property Let/Property Get pair. The array contains both a scalar and a host-owned object reference. The test reads the property, inspects the nested object, releases the returned array, reads the property again, releases the second result, and finally closes the evaluation context.

The final assertion checks that nested object reference clones and releases balance. This guards the ownership boundary at the aggregate return value rather than only at the top-level Variant kind.

## Validation

Committed but not executed locally. GitHub Actions results must be checked after the commit; no test pass is claimed in this log.

```sh
gofmt -w internal/interpreter/property_get_variant_array_object_ownership_test.go
go test ./internal/interpreter -run '^TestPropertyGetVariantArrayTransfersNestedObjectOwnership$' -count=1
go test ./...
go test -race ./...
go vet ./...
```

## Next work

Cover Property Get returning a UDT whose nested field contains an object, then exercise getter error unwinding and repeated/chained access. Ensure aggregate results preserve object identity and independently owned references across procedure-frame cleanup.
