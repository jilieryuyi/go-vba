# Development log — default-member array-element ByRef forwarding

Date: 2026-12-08

## Change

Extended `evaluateDefaultMemberArguments` to recognize the parser's VBA array-element form `CallExpression(identifier, ...)` as an assignable location only when the callee resolves to a visible array variable. It resolves that element once and forwards a live argument reference. Ordinary function calls continue through normal value evaluation and are not speculatively executed as l-values.

This completes the common default-member ByRef argument cases covered in this slice:
- simple variable;
- class/Host member property;
- explicit IndexExpression;
- VBA array element syntax such as `items(0)`.

Added `TestHostDefaultMemberInvocationForwardsArrayElementByRefReference`, which passes `items(0)` to a Host default member, lets the Host mutate the forwarded reference, and verifies the original array element changes.

## Validation

Commits are present on main. No successful Go test execution has been observed. The latest Actions run failed before runner allocation (`runner_id=0`, no steps); validation remains pending.

## Commits

- `4ed7234651563bc483ebfa630e7e136be2c413a4` — array element ByRef forwarding.
- `8bf5b98820822277b847876d74c7a0cc67fc034b` — regression test.
