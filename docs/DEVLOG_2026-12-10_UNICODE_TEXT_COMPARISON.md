# Unicode text comparison consistency — 2026-12-10

## Problem

Runtime text-mode relational comparison used `strings.ToLower`, while Scripting.Dictionary text-key comparison already used Unicode simple-fold equivalence classes. Lowercasing does not fully model case-insensitive Unicode equivalence. For example, Greek capital sigma, small sigma, and final sigma are equivalent under Unicode simple folding, but lowercasing leaves final sigma distinct.

## Change

- `CompareValues(..., CompareText)` now normalizes both strings through the shared `unicodeFoldKey` helper.
- Binary comparison remains byte/code-point sensitive and unchanged.
- Added regression coverage for all pairwise combinations of `Σ`, `σ`, and `ς`, including checks that Binary mode still distinguishes them.

This aligns runtime relational text comparisons with the portable Dictionary text comparer. It does not claim locale-specific VBA collation or host LCID behavior; those remain Host policy.

## Validation

Code and regression test are committed. The Go test suite, race detector, and gofmt have not been executed in this environment.

## Follow-up: invalid comparison modes

The public runtime comparison primitive now rejects unknown CompareMode values instead of silently treating every non-Text value as Binary. This prevents invalid enum values from masking caller configuration errors. Regression coverage includes out-of-range values 2 and 255.
