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


## CI status

- Push workflow run: `48000325075` (#15887).
- Both Go 1.23 test and Windows Native Automation jobs are marked failed by GitHub Actions.
- The Jobs API returned neither step details nor log URLs; the run published no actionable diagnostic in the available response. The failure cause is unknown, so this must not be represented as a source-level test failure or a passing test run.
- Local `gofmt` / `go test` execution has not been completed in this environment. Validation remains pending.


# Array-bound return-width hardening

The runtime stores array subscripts as signed 64-bit values, while VBA `LBound` and `UBound` expose a `Long` result. The interpreter previously cast the internal bound directly to `int32`, silently wrapping out-of-range values. The implementation now checks the signed 32-bit range and returns the runtime overflow error instead of a corrupted bound. Regression tests cover lower and upper bounds above and below the VBA `Long` range.

This preserves the wider internal index representation needed by host arrays while enforcing the VBA intrinsic's declared return width at the language boundary.
