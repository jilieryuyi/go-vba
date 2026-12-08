# Development log — VBA Array intrinsic (2026-12-08)

## Changes

Implemented the catalogued `Array` intrinsic in the interpreter. It returns a Variant array, clones its argument values through the runtime array constructor, and uses the active module's `Option Base` setting as the lower bound. The intrinsic accepts zero arguments and produces a zero-element, one-dimensional array whose upper bound is one less than its lower bound.

## Regression coverage

- `TestVBAArrayIntrinsicUsesModuleOptionBase` verifies Option Base 0 and 1, bounds, and element values.
- `TestVBAArrayIntrinsicEmptyArray` verifies the empty-array shape under Option Base 1.

## Commits

- `3f288906` — implement Array.
- `5320de07` — add Array and Option Base tests.

Tests were added but not executed in this environment. The latest GitHub Actions runs have failed without exposing step logs, so this entry makes no claim that the test suite passed.
