# Nested UDT Array-Field ByRef Alias Regression

Date: 2026-12-06

## Change

Added an interpreter regression test for a nested UDT field reached through a UDT array element:

`records(0).Payload.Value`

The test passes that exact l-value twice as `ByRef`, forwards both parameters through a second procedure, and checks that both aliases continue to address the same caller-side storage.

The expected final value is 6: the first callee increments the shared value from 2 to 3, then adds the first alias to the second alias (3 + 3).

## Why this case matters

The existing coverage separately exercises duplicate aliases for nested UDT fields and for array elements. This case composes both storage boundaries: array-element resolution followed by recursive UDT-field resolution. It guards against a future implementation accidentally turning the nested field into a detached Variant copy or creating independent parameter temporaries.

## Scope

This is a regression-test increment only. It does not add Office object-model behavior or duplicate the existing Go Office kernel. Office integration remains a later Host Adapter concern.

## Verification

The test has been committed, but it has not been executed in this environment. Run:

- `gofmt -w internal/interpreter/udt_array_nested_field_duplicate_byref_alias_test.go`
- `go test ./internal/interpreter -run TestDuplicateNestedUDTArrayFieldByRefAliasesSurviveForwarding -count=1`
- `go test ./...`

Do not treat this increment as verified until those commands pass in a Go-enabled runner.
