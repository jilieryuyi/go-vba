# Development status addendum — VBA Like literal closing bracket

Date: 2026-12-11

## Change

The VBA Like character-class parser now accepts a literal closing bracket when it appears as the first character in the class body. Examples include `[]]` (matches a closing bracket) and `[!]]` (matches any character except a closing bracket).

The parser still requires a distinct closing bracket to terminate the class. Unterminated forms such as `[]` and `[!]` remain invalid.

## Regression coverage

Added `internal/runtime/like_test.go` cases for:

- Literal closing bracket classes.
- Classes containing a literal closing bracket and additional members.
- Negated classes.
- Ranges following a literal closing bracket.
- Unterminated class rejection.

## Commits

- `362b7c91f90403673553c4244b7cbeb6b6cd46fa` — parser support.
- `aab78e659f68347de40ef619e8812c9a73e27fae` — regression tests.

## Validation

No Go test execution is claimed in this session. Formatting, compilation, unit tests, race tests, vet, and Windows CI remain pending.
