# Development log — VBA Choose and Switch intrinsics (2026-12-08)

## Implemented

### Choose

`Choose(index, choice1, ...)` now:
- validates that an index and at least one choice are supplied;
- converts the index through the runtime's `LongLong` conversion;
- returns the selected choice as a cloned Variant;
- returns `Null` for an index outside the 1-based choice range.

### Switch

`Switch(test1, value1, test2, value2, ...)` now:
- requires one or more complete test/value pairs;
- converts each test to VBA Boolean in order;
- returns a clone of the value associated with the first true test;
- returns `Null` when no test is true.

Both intrinsics use the existing built-in call path, which evaluates all positional argument expressions in source order before function dispatch. Errors in otherwise unselected values are therefore observable.

## Regression coverage

- `TestVBAChooseIntrinsic`: first/middle/last choices, out-of-range Null, selected Null, arity, and eager argument evaluation.
- `TestVBASwitchIntrinsic`: first match, later match, no match, selected Null, malformed pairs, and eager evaluation of later arguments.

## Compatibility notes

Choose fractional-index behavior is currently inherited from the runtime's `LongLong` conversion path and still needs direct conformance verification against Microsoft VBA. These focused implementations do not imply full intrinsic-library compatibility.

## Commits

- `02891f72` — Choose implementation.
- `3349d4b5` — Choose tests.
- `464927c4` — Switch implementation.
- `8f0ed94a` — Switch tests.
