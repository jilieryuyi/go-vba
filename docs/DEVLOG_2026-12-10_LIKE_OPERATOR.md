# VBA Like operator — 2026-12-10

## Implementation

- Added the runtime `Like` primitive for String Variants.
- Supports `*` (zero or more characters), `?` (one character), `#` (ASCII digit), bracket lists/ranges, and `[!...] ` negated classes.
- Text mode uses Unicode-aware case-insensitive regular-expression matching; Binary mode remains case-sensitive.
- Routed the parser's existing `Like` keyword through the interpreter's binary operator dispatcher, so module `Option Compare` controls matching.
- Added runtime pattern tests and interpreter-level Option Compare tests.

## Deliberate limits

- Current implementation requires String operands; VBA's broader coercion behavior still needs compatibility work.
- Character ordering/range semantics are Unicode code-point based, not Windows locale/LCID collation.
- Malformed patterns currently return Type Mismatch; exact VBA error 93 mapping remains follow-up work.
- Null/Error propagation follows the runtime's shared binary propagation contract.

## Validation

Tests were added but not executed in this environment. Run `go test ./internal/runtime ./internal/interpreter` and then the full suite before release.


## Follow-up hardening

- Like operands now use the runtime's shared `Convert(..., StringKind)` path, covering supported scalar Variant-to-String conversions and preserving Null/Nothing/Error conversion behavior.
- Malformed character classes and invalid ranges now surface VBA runtime error 93 (`Invalid pattern string`) rather than generic Type Mismatch.
- `*` and `?` now match line breaks as characters in a VBA string.
- Fixed interpreter dispatch so Like actually receives the module's `Option Compare` mode; Database mode correctly requires a host collation provider.
- Added tests for scalar coercion, Empty, error 93, line breaks, and Database-mode rejection.
