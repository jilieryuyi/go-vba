# 2026-12-05 — Office-style Automation dispatch signature fixtures

## Scope

Added host-neutral Office-style dispatch signature fixtures to exercise the final projection from Type Library parameter metadata into the runtime adapter request. The tests deliberately avoid Windows COM activation so the portable contract remains testable on every platform.

## Coverage

- A method signature with a positional BSTR input, an LCID parameter, and an [out, retval] IDispatch result.
- LCID and retval are projected as reserved Missing slots, while their raw PARAMFLAGS remain available to the adapter.
- PropertyPut and PropertyPutRef remain distinct invocation kinds and preserve the assigned Variant payload.
- Mismatches between normalized LCID/retval fields and raw PARAMFLAGS are rejected at the dispatch boundary.

## Verification status

The GitHub connector can write repository files but this workflow has no local Go toolchain execution. No test pass is claimed. The repository's current Actions failures have reported missing job steps/logs, so the focused fixture test, `go test ./...`, race test, and vet still require a functioning runner.

## Next

Connect real imported Type Library descriptors to these fixtures, then add adapter contract tests for LCID omission, retval normalization, property-put named argument ordering, and returned object identity.


## Follow-up — dispatch argument shape validation

The dispatch boundary now rejects two malformed argument shapes before handing data to a host adapter:

- A source-level required parameter cannot be represented by the Missing sentinel. Optional parameters remain eligible for Missing; LCID and retval slots remain reserved metadata slots.
- Variadic values are accepted only for ParamArray parameters. ParamArray omission is represented by an empty variadic list, not Missing.

Focused tests cover all four cases, including the valid Optional Missing path. These are contract-level changes; CI execution is still required before claiming they pass.


## Follow-up — named arguments and property setter value slot

Semantic argument binding now records whether each supplied parameter originated from a named VBA argument. The runtime-neutral dispatch descriptor preserves that bit together with the parameter name, allowing a platform adapter to resolve named DISPIDs without guessing from the final parameter order.

For PropertyPut and PropertyPutRef, the final visible parameter (excluding reserved LCID/retval slots) is marked as the assigned property value. The runtime exposes the Automation reserved DISPID_PROPERTYPUT value (-3), so a COM adapter can encode that argument correctly.

Coverage includes named source arguments in semantic binding, preservation through dispatch projection, and property setters with index arguments plus the assigned value. This is metadata preparation; actual COM DISPPARAMS packing and Windows integration remain open.
