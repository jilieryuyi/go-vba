# Development status — Property setter input-only value semantics

Date: 2026-12-09

## Implementation

Aligned the interpreter's final Property Put/PutRef value-slot validation with semantic binding rules.

A property setter's assigned-value slot is an input value. It cannot be:
- VBA/COM ByRef;
- [out]-only;
- [in,out];
- Optional or defaulted;
- ParamArray.

The interpreter gate now rejects all three reference/output forms, not merely [out]-only. This prevents a descriptor from passing the runtime validation gate with a value-slot contract that semantic binding itself disallows. Unspecified direction metadata remains accepted for providers that omit direction flags.

## Tests

- Extended interpreter tests for ByRef input and [in,out] setter value slots.
- Extended semantic binding metadata tests for ByRef, [out], and [in,out] setter value slots.
- Existing valid Property Put and Property PutRef input-value cases remain covered.

## Commits

- `17e0d1ddc7d1ff52daafe58be14bd91fd5cac7fe` — align interpreter setter direction rules.
- `68f2203cc81b67d79e69f0935cc858f45e170b94` — cover ByRef setter slots.
- `3b807d2bf5ffa3fb5097275d527a0d603033d78a` — cover semantic binding rejection.

## Validation

No successful Go test run is available. The latest Actions runs have failed with empty job step lists, which provides no compiler or test diagnostics. A functioning runner is still required for gofmt verification, focused tests, full tests, and Windows native Automation integration.
