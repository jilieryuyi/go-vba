# Development log — byte-oriented string intrinsics (2026-12-08)

## Changes

Implemented two already-catalogued VBA intrinsics in the interpreter:

- `AscB(expression)`: obtains the low-order byte of the first UTF-16 code unit and returns it as a VBA Integer (0–255).
- `ChrB(charcode)`: accepts a byte value from 0 through 255 and returns a one-code-unit string.

The implementation deliberately makes the Windows Automation/BSTR little-endian byte interpretation explicit. It does not claim that the locale/code-page-sensitive `Asc` and `Chr` functions are implemented; those require a deliberate host code-page policy rather than silently assuming a process locale.

## Tests

Added `TestVBAByteStringIntrinsics` for ASCII, a non-ASCII BMP character, the 255 boundary, NUL construction, empty input, and out-of-range values.

## Commits

- `ff477046` — implement AscB and ChrB.
- `a8049d97` — add byte intrinsic regression tests.

Tests were added but could not be executed in this environment; GitHub Actions currently returns failed jobs without step logs, so no pass/fail conclusion is inferred.
