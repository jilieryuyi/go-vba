# Filter intrinsic implementation

## Scope

Implemented the VBA `Filter` intrinsic for one-dimensional arrays of strings.

- Accepts the source array, match text, optional include flag, and optional compare mode.
- Supports binary (0) and text (1) substring matching.
- Returns a zero-based one-dimensional Variant array regardless of the active module's `Option Base`.
- Preserves source order and returns a valid empty array when no values match.
- Rejects non-arrays, multidimensional arrays, non-String elements, and unsupported compare modes.

## Regression coverage

Covers include/exclude behavior, text comparison, empty match text, no matches, empty input, zero-based result bounds under `Option Base 1`, and invalid argument cases.

## Verification

The change is committed with source-level regression tests. No local Go test execution is available in this workflow; CI must provide an actual runner result before this change is described as test-passing.

## Compatibility boundary

This is a VBA language-runtime intrinsic. It does not add Office object-model behavior and does not change the Host Adapter boundary.
