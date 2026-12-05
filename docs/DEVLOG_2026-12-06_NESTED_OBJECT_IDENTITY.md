# Nested object identity resolution for VBA Is — 2026-12-06

## Runtime change

The runtime's `ObjectIs` operation already honored `ObjectIdentityProvider`, but `objectIdentity` unwrapped only one view. A host adapter can legitimately expose a view over another transparent view, so a two-layer reference could compare unequal to the concrete reference even when both ultimately identify the same object.

Changed `internal/runtime/object_identity.go` to resolve the full identity chain. The traversal:

- follows each `VBAObjectIdentity()` link until reaching the concrete pointer;
- returns the concrete pointer identity for comparison;
- rejects value-backed objects, as before;
- detects cycles and rejects pathological chains beyond a bounded depth with `ErrNotComparable`.

No Office-specific type or COM behavior was added to the runtime.

## Regression coverage

Added `internal/runtime/object_identity_chain_test.go`:

- nested interface/host views compare equal to their concrete object;
- cyclic identity providers are rejected;
- excessively deep identity chains are rejected.

## Commits

- `2535c426` — resolve nested identity views in `Is`.
- `0ca07241` — add nested, cyclic, and excessive-chain tests.

## Verification

The previous Actions runs in this repository failed before job startup with runner ID 0 and zero steps. The new commits have not yet produced an executable test result. No local Go test run is claimed.

## Next target

Add interpreter-level VBA syntax coverage for `Is` across interface variables, concrete variables, and host interface projections, then check object-array element references and ByRef aliases against the same identity contract.
