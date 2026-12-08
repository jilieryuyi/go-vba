# Development log — default-member ByRef member/index l-values

Date: 2026-12-08

## Change

Extended `evaluateDefaultMemberArguments` so explicit member expressions and explicit index expressions are resolved as assignable l-values before the default-member call. The resolver reads the value once and forwards a `defaultMemberCellArgumentReference` when the resolved storage is not constant.

This closes a gap in default-member argument forwarding: simple identifiers already carried caller references, while expressions such as `source.Value` and explicit array index expressions previously fell through to value-only evaluation. A Host default member that mutates a ByRef argument can now write through the member/element storage proxy.

Added `TestHostDefaultMemberInvocationForwardsMemberPropertyByRefReference`, which passes `source.Value` to a Host default member, has the Host write through the argument reference, and verifies the source Property Let receives the updated value.

The implementation deliberately does not attempt to resolve arbitrary `CallExpression` arguments as l-values: a call may be a function with side effects and speculative resolution could evaluate it twice. That requires signature-aware call-target classification.

## Validation

The code and regression test are committed. A successful Go test run has not yet been observed; CI runner allocation has been unreliable. Keep validation pending until a runner executes the Go 1.23 jobs.

## Commits

- `3b1b175677989cd3725acdfce77ac30ec89732e8` — member/index l-value ByRef forwarding.
- `72b6c2235f95b2124d02356f3994d254051c9614` — scope resolution error variable.
- `835022bc7ad6ccde8c9d07c36b4810c0d4ef2b68` — regression test.
