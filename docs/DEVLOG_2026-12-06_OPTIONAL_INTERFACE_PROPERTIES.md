# Optional indexed interface properties — 2026-12-06

## Added coverage

Added `TestImplementsOptionalIndexedPropertyUsesContractDefault` to `internal/interpreter/class_interface_property_test.go`.

The interface and its private implementation both declare an Optional indexed parameter with the same default value, but use different parameter names. The test covers:
- Property Let with the index omitted.
- Property Get with the index omitted.
- Property Let with a named explicit index.
- Property Get with a named explicit index.

The accessor bodies make the effective index observable in the returned value, so incorrect omission/default binding or a shift between the index and assigned-value slots is detected.

## Commit

- `a6cb9a4d` — test: cover Optional indexed interface properties.

## Verification

CI run `47550967771` completed with both Go 1.23 jobs reported as failed. The job API returned no step details and no logs URL. Failed jobs were re-run, but no diagnostic output is available. No local Go test execution is claimed; verification remains pending.

## Next

Investigate interface-typed ByRef and ByVal parameter passing, including reassignment through ByRef and concrete object identity through ByVal. Continue only with runtime behavior supported by the existing object-variable and argument-binding semantics.
