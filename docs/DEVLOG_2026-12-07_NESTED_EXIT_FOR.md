# Nested loop Exit For control-flow regressions

Date: 2026-12-07

## Change

Added interpreter-level regression coverage for the rule that `Exit For` exits only the innermost active loop.

- Nested `For` inside `For`: the inner loop exits on its first iteration, while the outer loop completes all iterations.
- Nested `For Each` inside `For`: each outer iteration starts a fresh enumeration, exits the inner enumeration once, and continues the outer loop.
- Both cases assert body visit counts, outer-loop tail counts, and execution of the statement following the outer loop.

This increment adds tests only; it does not change runtime control-flow implementation.

## Commits

- Initial nested-loop regression: `ba60d9c134a19330c3b1940cd1d1ee046fb9397d`
- Remove assumptions about loop variable terminal values: `d12c57c65cba79ce7f03041be6f64f9942c580a6`
- Add mixed For / For Each coverage: `740e81b8dca4ad36d9c0a8692a96e63630a45efb`

## Verification

No local Go toolchain execution is available in this session. The CI workflow exists and is active, but no workflow run was returned for the new commits. gofmt, focused interpreter tests, full `go test ./...`, race, vet, and Windows native Automation remain unverified.
