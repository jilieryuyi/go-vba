# Development log — VBA Choose intrinsic (2026-12-08)

## Implementation

Registered `Choose` as a built-in interpreter intrinsic.

The implementation:
- requires an index and at least one choice expression;
- converts the index through the runtime's `LongLong` conversion path;
- returns the selected choice as a cloned Variant, preserving its kind;
- returns `Null` when the converted index is outside the 1-based choice range.

The existing call evaluator evaluates positional arguments in source order before invoking the intrinsic. Consequently, unselected choice expressions are evaluated too; errors in them are observable.

## Tests

Added `TestVBAChooseIntrinsic` for first/middle/last selection, out-of-range Null results, selected Null preservation, arity validation, and eager evaluation.

## Compatibility boundary

This implementation follows the runtime's existing numeric conversion semantics for the index. VBA's exact fractional-index rounding behavior should be verified against the target Office/VBA versions before claiming full compatibility. The intrinsic is implemented; this note intentionally records that remaining conformance question.

## Commit

- `02891f72` — implement Choose.
- `3349d4b5` — add Choose regression tests.
