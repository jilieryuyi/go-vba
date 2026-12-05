# Enum constant resolution

## Change

Added `Library.ResolveEnumValue(enumName, memberName)` as a host-neutral enum lookup API. It follows local alias chains, uses case-insensitive VBA-style type/member names, and rejects non-enum targets, missing members, non-constant members, and constants without values. External aliases are deliberately not guessed; callers must use provider-backed resolution so library identity remains explicit.

## Regression coverage

Tests cover alias-to-enum resolution, case-insensitive lookup, and invalid target/member/value cases.

## Verification

Code and tests committed. Go tests were not executed locally in this workflow; CI remains the source of execution results.


## Provider-backed Enum resolution

Added `Library.ResolveEnumValueWithProvider` to resolve an Enum through an explicitly declared cross-library alias chain. The method obtains the canonical `TypeIdentity`, loads and validates the declaring library through the provider boundary, verifies the exact resolved type identity, and then performs case-insensitive constant lookup. Local and provider-backed paths share the same member validation helper. Regression tests cover a successful external alias chain and rejection of an alias resolving to an interface.

Go tests were not run locally. CI runs have failed without accessible logs or step details; do not interpret this as a passing test result.
