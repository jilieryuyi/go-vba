# Development status addendum — VBA IIf intrinsic (2026-12-08)

## Implementation

Registered the VBA `IIf` intrinsic in the interpreter.

- Requires exactly three positional arguments.
- Converts the condition to VBA Boolean using the runtime conversion path.
- Returns a clone of the selected Variant, preserving its runtime kind and ownership semantics.
- Preserves VBA's eager evaluation behavior: the interpreter evaluates all argument expressions in source order before invoking the intrinsic. An error in the unselected result expression therefore remains observable.

## Regression coverage

Added `TestVBAIIfIntrinsicAndEagerEvaluation` for:
- True and False selection;
- comparison expressions as conditions;
- preservation of selected Variant type (`Null`);
- eager evaluation of an unselected division-by-zero expression;
- too few and too many arguments.

## Compatibility note

This is a focused intrinsic implementation, not a claim of complete VBA expression compatibility. The current generic built-in call path evaluates positional arguments before invoking the function, which is the behavior relied upon here.

## Commits

- `0a9ccd22` — register and implement `IIf`.
- `e53d1d3c` / `2976179c` — add and refine regression coverage.
