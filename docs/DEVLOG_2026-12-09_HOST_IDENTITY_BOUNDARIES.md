# Host property receiver identity boundary tests — 2026-12-09

## Scope

This batch extends P10 external property-reference identity coverage. It does not change the identity algorithm or introduce Office object-model behavior.

## Added regression coverage

- Pointer and value forms of the same concrete Go adapter type use distinct receiver identity domains even when HostObjectIdentity() returns the same local key.
- Repeated references to the same value receiver and the same pointer receiver remain stable.
- A non-comparable value receiver whose HostObjectIdentity() panics fails closed (returns no inferred identity).
- A typed-nil pointer adapter whose identity method panics also fails closed.

## Commits

- e6e9d6b38061d37dfc09fc6040c8792dfbdc54b4 — pointer/value receiver identity separation.
- 91c8799007c852f5497bc352820a855bbf8895b2 — invalid identity-provider failure cases.

## Verification

The GitHub Actions lookup for the latest push commit returned no workflow runs. These tests are committed but are **not verified as passing**. Do not infer a green build from the absence of runs.

## Next

Continue the P10 audit with:
1. empty/whitespace adapter identity values and repeated identity-provider calls;
2. interface-view canonicalization combined with typed-nil and disposed wrappers;
3. property index identity across reordered named arguments and omitted Optional parameters;
4. proxy revision invalidation and cleanup after normal return, error recovery, reset, and disposal.

Keep identity inference fail-closed: never derive Host storage identity from formatting, transient wrapper addresses, or guessed object equivalence.
