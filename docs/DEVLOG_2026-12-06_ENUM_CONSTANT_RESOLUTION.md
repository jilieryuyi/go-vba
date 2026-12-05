# Enum constant resolution

## Change

Added `Library.ResolveEnumValue(enumName, memberName)` as a host-neutral enum lookup API. It follows local alias chains, uses case-insensitive VBA-style type/member names, and rejects non-enum targets, missing members, non-constant members, and constants without values. External aliases are deliberately not guessed; callers must use provider-backed resolution so library identity remains explicit.

## Regression coverage

Tests cover alias-to-enum resolution, case-insensitive lookup, and invalid target/member/value cases.

## Verification

Code and tests committed. Go tests were not executed locally in this workflow; CI remains the source of execution results.
