# Interface-typed Property Set validation — 2026-12-06

## Regression coverage added

Added `internal/interpreter/class_interface_property_assignment_validation_test.go`.

The fixture declares a public interface property whose value type is another VBA interface. A class implements the holder interface and stores the child reference behind a private backing field. The test:

1. assigns a valid implementing child through the interface-typed Property Set;
2. attempts to replace it with an unrelated class;
3. requires the invalid assignment to return an error;
4. reads the property again and verifies the original concrete object remains stored.

This exercises the complete path across interface-view dispatch, Property Set argument binding, declared object-type validation, and backing-field mutation. It complements the direct interface-variable assignment regression test.

## Commit

- `cf7fc906` — add incompatible interface Property Set regression coverage.

## CI status

GitHub Actions run `47551646149` failed before either job started. Both jobs report `runner_id: 0`, an empty runner name, and zero steps. No Go compiler or test process ran, so this is an infrastructure/runner-allocation failure, not a test result. The new regression remains unverified until a runner executes the workflow.

## Next implementation target

The next code change should centralize object-reference assignment validation so local variables, class fields, array elements, property setters, and host-backed cells apply the same declared-type and interface compatibility rules before committing a reference. Preserve the current distinction between concrete class identity and interface view identity, including VBA `Is` semantics.
