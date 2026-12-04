# 2026-12-04 — Symmetric named host Property Let/Set

## API surface

Added `classInstance.LetMemberWithNamedArguments` as the scalar-value counterpart to `SetMemberWithNamedArguments`. Existing positional `LetMemberWithArguments` and `SetMemberWithArguments` remain available and delegate to the named-argument entry points.

Added runtime capability interfaces:

- `NamedIndexedMemberLetWriter`
- `NamedIndexedMemberSetWriter`

Host adapters can discover these optional capabilities without changing the existing positional interfaces.

## Shared binding behavior

Both host assignment kinds use `invokePropertySetter`, which performs the same signature validation and index-argument preflight. The final assigned value remains separate from index arguments. This keeps Property Let and Property Set aligned for case-insensitive parameter lookup, out-of-order named indexes, positional-before-named ordering, duplicate and unknown names, Missing handling, and required index validation.

## Tests

- `TestHostIndexedPropertyLetSupportsNamedIndexArguments`
- `TestHostIndexedPropertyLetPreflightsNamedIndexArguments`
- Compile-time assertions that `classInstance` implements both named writer interfaces.

The tests cover scalar value binding and rejection of malformed named index layouts.

## Commits

- Let API: `979796ccdf3b567fa4d85ab04a6b0abbd3a58d65`
- Let tests: `ca465102b06e3e5c04d48e987aee902bda75496b`
- Runtime capability interfaces: `156811643d6f22daf762d37489bbc8a694e667fa`
- Compile-time interface assertions and test source correction: `6714c2b8c89042a9b8e81acc56b7942f42264890`

## Validation status

No successful Go test execution is claimed. Recent Actions runs have failed without usable step logs; the CI environment must be diagnosed separately.
