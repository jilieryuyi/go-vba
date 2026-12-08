# Split text-comparison compatibility correction

## Change

The interpreter's `Split(expression, delimiter, limit, compare)` implementation previously accepted compare mode 1 but still used case-sensitive `strings.Split`. It now performs case-insensitive delimiter matching for `vbTextCompare`.

- Binary comparison keeps the existing byte-exact split behavior.
- Text comparison matches Unicode case-fold equivalents at UTF-8 rune boundaries.
- The source text is never lowercased, so byte offsets and original spelling are preserved.
- The delimiter's actual matched byte span is used when advancing, which handles case-fold equivalents whose UTF-8 encodings have different byte lengths.
- `limit = 0` returns an empty array; positive limits preserve the unsplit remainder as the final element; `limit = -1` is unlimited.
- An empty delimiter returns a one-element array containing the original expression.

## Regression coverage

Added interpreter-level tests for case-insensitive delimiters, positive and zero limits, binary comparison, and Unicode simple-fold matching (long s versus ASCII s).

## Scope and validation

This is a VBA language-runtime correction only. It does not introduce Office object-model dependencies. CI must confirm the tests; no successful runner result is claimed by this change.
