# String runtime hardening — 2026-12-10

## Changes

- Fixed the Like compiler import and ensured malformed regular-expression character ranges are translated to VBA error 93.
- Reworked text-mode Replace matching to locate matches on the original UTF-8 string with Unicode simple-fold equality. This avoids using byte offsets from a lowercased copy to slice the original string (which corrupts multibyte characters such as the Kelvin sign).
- Added a shared rune-boundary-aware folded substring locator and applied it to InStr, InStrRev and Replace text-mode paths.
- Made Replace with an empty find string or zero replacement count a no-op, avoiding a non-terminating text-mode loop for an empty search string.
- Added regression tests for Unicode case-insensitive search/replacement, empty Replace search, zero count, and invalid Like ranges.

## Compatibility notes

- Text matching uses Go's Unicode simple-fold behavior, not Windows locale/LCID collation.
- Database Compare still requires a host collation provider.
- String indexing is currently code-point based in several built-ins; full UTF-16 BSTR code-unit compatibility remains a separate task.

## Validation

Tests were added but not executed in this environment. Run `go test ./internal/runtime ./internal/interpreter` and then `go test ./...` before release.


## Follow-up: UTF-16 length and InStr compare validation

- Corrected an InStr validation defect: vbTextCompare (1) was accepted by the search implementation but rejected by the argument-validation branch. Explicit compare mode 1 and the module's Option Compare Text now reach the Unicode-fold search path.
- Changed Len to count UTF-16 code units, matching VBA BSTR length semantics for supplementary-plane characters. LenB already counts UTF-16 bytes for String values.
- Added interpreter regression coverage for InStr with explicit and module-default text comparison and for Len/LenB on supplementary-plane text.
- Left, Right, Mid, and search start positions still use code-point indexing in this implementation. Correctly representing a sliced unpaired UTF-16 surrogate requires a deliberate BSTR representation decision; it is not silently claimed as complete.
