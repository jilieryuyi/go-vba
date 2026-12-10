# Development status addendum — Like matcher equivalence and edge cases

Date: 2026-12-11

## Change

Expanded the VBA Like regression suite beyond individual examples:

- Exhaustively compares the iterative matcher with a bounded recursive reference matcher across short input strings and combinations of literal, wildcard, digit, positive-class, and negated-class tokens.
- Exercises both binary and text comparison modes in the equivalence matrix.
- Adds direct Like-level tests for CompareText/CompareBinary behavior and Null, Error, and Nothing propagation.
- Verifies exact UTF-16 payload matching, including a supplementary surrogate pair and an isolated surrogate code unit.

The recursive reference matcher is test-only and bounded to short generated inputs; production matching remains iterative.

## Commits

- `4fbfe625f34b2fdd5b383d10579bfcaa5214f1f0` — exhaustive matcher equivalence tests.
- `f9fabaa51bf7018cd1c24fca4adf226d540913e4` — comparison mode, propagation, and UTF-16 tests.

## Validation

GitHub Actions for the preceding matcher commits continued to fail before job steps were initialized (`steps=null`). No local Go compiler or test result is claimed for these changes.
