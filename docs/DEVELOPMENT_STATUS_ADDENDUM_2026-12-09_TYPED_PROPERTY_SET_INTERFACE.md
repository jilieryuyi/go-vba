# Development status — typed Property Set interface validation

Date: 2026-12-09

## Implementation

Extended the external `Property PutRef` pre-dispatch guard to validate registered interface types declared by the final setter value parameter.

Behavior:

- `Nothing` remains valid for every object-reference property.
- Generic `Object`, `IDispatch`, and `IUnknown` declarations accept any object reference.
- When the setter's declared value type resolves to a registered Type Library interface/dispatch type, the interpreter queries that exact interface identity before calling the host.
- An object that does not implement the declared interface is rejected with `ErrInvalidInterfaceImplementation`.
- Explicit parameter Type Library identity takes precedence; otherwise the member's declaring Type Library is used.
- Ambiguous interface declarations are rejected rather than guessed.
- Unregistered provider-specific types remain adapter-validated; the portable interpreter does not invent interface metadata.

The validation is still limited to `Property PutRef`; `Property Put` remains value assignment and is not subject to object/interface restrictions.

## Regression coverage

- Existing Property Set object/Nothing acceptance and scalar rejection cases.
- Registered interface type accepted when the assigned object reports support.
- Registered interface type rejected when the assigned object does not implement it.
- Property Let scalar/object values remain unconstrained by this guard.

## Commits

- `93cea5cc6cd2b535ec5ef0eb508bb9d6afba00f5` — resolve and validate registered setter interface types.
- `877624ddda20dd60a0bd389250b25836bffd1669` — add typed-interface validation cases.
- `e70b998970692d3da98c9cea55dba9844f23a24a` — update tests for the context-aware validator.

## Validation

The GitHub Actions run `48160766034` failed before executing any job steps; both jobs report zero steps. No Go compilation or test result is available. The code and tests are committed but must not be described as verified.
