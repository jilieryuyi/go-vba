# Development log — LBound and UBound intrinsics (2026-12-08)

## Changes

Implemented interpreter support for VBA `LBound` and `UBound`.

- Both functions accept an array and an optional one-based dimension argument.
- Omitted dimension defaults to 1.
- Bounds are read from the runtime Variant array metadata, not inferred from element count or Option Base.
- Invalid receivers, dimensions below one, dimensions beyond the array rank, and invalid arity return errors.
- Empty allocated arrays preserve their runtime lower/upper-bound representation.

## Tests

`TestVBALBoundAndUBoundIntrinsics` covers Option Base 1, omitted and explicit dimension 1, empty arrays, non-array arguments, invalid dimensions, and arity errors.

## Commits

- `f175047f` — implement LBound and UBound.
- `62c0deb9` — add intrinsic regression tests.
- `4d2d6dff` — return VBA `Long` values, matching the intrinsic return type.

Tests were added but not executed in this environment. The latest workflow result is checked separately; absent job logs are not treated as evidence of a source-level test failure.
