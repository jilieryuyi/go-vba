# 2026-12-05 — Expand external ParamArray into Automation arguments

## Problem

The external Type Library binding layer retained ParamArray values in DispatchArgument.Variadic, but the platform-neutral DISPPARAMS builder emitted only the placeholder Value. The Windows native adapter consumes the built Arguments slice, so the actual variadic elements were not represented in rgvarg.

## Change

- Expand every ParamArray element into an ordinary positional dispatch argument.
- Preserve source element values by cloning each Variant.
- Let the existing positional reversal produce COM rgvarg order across fixed arguments and ParamArray elements.
- An empty ParamArray contributes zero arguments.
- Reject named, Missing, and ByRef ParamArray containers, Missing elements, and variadic payloads on ordinary parameters.

## Tests

- Runtime tests cover element expansion/order, empty ParamArray, and invalid shapes.
- Interpreter integration tests exercise BindArguments → BuildExternalDispatchRequest → BuildAutomationDispatchParameters, including empty ParamArray behavior.

## Commits

- 07fdf7d0ebd06d0637379fc353b40d1a0fd10685 implementation.
- c0371d3e460d9274cb0767de61eceb3fa43f3967 runtime regressions.
- 17444675c05fc3b26beb2a1f85f0f66eeda94973 self-contained invalid-shape fixture.
- e2bbedab1768098e2457f4394bd7b8430236cace interpreter integration.
- 971d87d912c96356816d49b848d5b4c616f42e04 and 9eff91f7bc3c3a621eb83a481d9e9df2114fb29 correct runtime Kind assertions.

CI runner allocation is still failing before any step starts. No test-pass claim is made.

## Follow-up: Optional Missing and ByRef

Optional Missing argument holes are preserved as Missing values in the positional slot sequence and remain in the named-argument prefix when supplied by name. Added tests assert these layouts after COM reversal.

A supplied Optional ByRef parameter still requires caller storage. An omitted Optional ByRef parameter has no caller storage and must instead be marshaled as the by-value Missing sentinel. BuildExternalDispatchRequest now projects ByReference=false for omitted slots, and the regression exercises the final DISPPARAMS layout to ensure native marshaling will not demand a nonexistent reference.

Additional commits: 641a2e82 (Missing-hole tests), 695e5bfc (fix), 50d4a584 (end-to-end regression).

## Follow-up: parameter identity guard

Duplicate parameter identity validation now runs before ParamArray expansion. This prevents a ParamArray slot from bypassing case-insensitive duplicate checks. A regression covers a ParamArray slot colliding with another argument name.

Commits: 00c573fd (implementation), b1266d8c (regression).
