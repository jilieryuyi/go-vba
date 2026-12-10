# Development status addendum — iterative VBA Like matcher

Date: 2026-12-11

## Change

Replaced recursive memoized matching in `internal/runtime/like.go` with iterative dynamic programming using two rolling rows.

The previous matcher recursively explored wildcard transitions. Its call depth could grow with the input BSTR length. The iterative matcher preserves the same token semantics while avoiding an input-proportional Go call stack and reducing per-state map allocation.

Token matching for single UTF-16 code units is centralized in `likeTokenMatchesUnit`; wildcard, single-character, digit, literal, positive class, and negated class behavior remain represented by the parsed token stream.

## Regression coverage

Added a long-input test using a 100,000-character value and wildcard patterns that match and do not match.

The preceding literal-closing-bracket cases remain in the same test file.

## Commits

- `117a522ce7ca6122f477b34422894030b8dc0b2e` — iterative matcher.
- `93b8d072b4c382bbe4a6e433b59ea68bd273a04b` — long-input regression test.

## Validation

No local Go test execution is claimed. The prior GitHub Actions rerun for the closing-bracket change completed with failure before job steps were initialized (`steps=null`); this does not provide a compiler or test result. The new commits require CI observation and local validation.
