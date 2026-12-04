# 2026-12-04 — Named arguments for host Property Set

## API

Added `SetMemberWithNamedArguments(name, arguments, value)`. The existing positional `SetMemberWithArguments` remains source-compatible and delegates to the new entry point.

## Binding behavior

- Named index arguments resolve case-insensitively against the Property Set index signature.
- Named arguments may be supplied out of declaration order.
- Positional arguments may precede named arguments; positional arguments after the first named argument are rejected.
- Unknown names, duplicate bindings, missing required indexes, and Missing for required indexes are rejected during preflight.
- Structural validation completes before Optional defaults are evaluated or ByRef cells are created.
- The assigned Property Set value is bound separately from index arguments.

The mapping reuses the interpreter's shared `findNamedParameterIndex` and `nextUnassignedParameterIndex` helpers, so property and ordinary procedure binding share name resolution and positional cursor rules.

## Tests

- `TestHostIndexedPropertySetSupportsNamedIndexArguments`
- `TestHostIndexedPropertySetPreflightsNamedIndexArguments`

These cover out-of-order, case-insensitive named indexes, object identity preservation, unknown names, duplicate names, and positional-after-named rejection.

## Commits

- Implementation: `a54861a5cf890006e759fdb98694f9e96295a424`
- Initial regression tests: `411c6bbe33257d0bfdf153b4e15c3c3fcbb6ba39`
- Object identity assertion: `cf2b52910204d0125fc52efde76dbfd1ee934cd4`

## Validation

The GitHub Actions run for the test commit failed immediately without exposing job steps; the log endpoint returned 404. No successful Go test run is claimed.
