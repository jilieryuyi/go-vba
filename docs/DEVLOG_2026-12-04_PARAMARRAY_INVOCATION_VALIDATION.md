# 2026-12-04 — Validate pre-bound ParamArray values

- Hardened the final procedure invocation boundary for `ParamArray`: a structurally valid final ByVal Variant ParamArray parameter must also receive a runtime `ArrayKind` value.
- Ordinary source calls already pack trailing arguments into a Variant array. Internal dispatch and host-facing paths can provide pre-bound `procedureArgument` values directly; previously those paths could bind a scalar into a ParamArray variable, violating the runtime contract and deferring failure until later array use.
- Added a direct invocation regression that passes a scalar pre-bound value and expects `ErrUnsupportedArgument`.
- Implementation commit: `c5f1b16`; regression commit: `e4dd578`.
- Local Go tests and formatting remain unverified; recent Actions jobs fail before allocating a runner.
