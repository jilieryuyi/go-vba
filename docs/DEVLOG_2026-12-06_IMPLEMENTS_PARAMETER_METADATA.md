# Implements parameter metadata compatibility — 2026-12-06

## Scope

Harden class registration for `Implements` contracts. The implementation member may use a different parameter name from the interface member, because named arguments are translated through the interface view. Its calling contract must nevertheless preserve the parameter semantics.

## Regression coverage

`TestRegisterClassModuleRejectsIncompatibleImplementsParameterMetadata` checks registration rejection for:

- `ByRef` contract implemented as `ByVal`, and the reverse mismatch.
- A contract `ParamArray` implemented as an ordinary parameter, and the reverse mismatch.
- An Optional contract implemented as a required parameter.
- Different Optional default expressions.

Each rejected class must remain absent from the class registry.

`TestRegisterClassModuleImplementsSignatureIgnoresParameterNames` verifies that a compatible implementation can rename the parameter while retaining `ByRef`, `Optional`, type, and default metadata.

## Implementation assessment

No production change was needed in this batch. `sameProcedureSignature` already compares parameter passing mode, Optional and ParamArray flags, array shape and bounds, default expressions, and type references. The new tests make those existing rules explicit at the public registration boundary.

## Verification

- Go 1.23.2 was previously available, but local repository checkout was blocked by outbound DNS/network restrictions.
- Latest Actions run `47549014706` completed as failure; both jobs returned `steps: null` and `logs_url: null`. No runner steps or test output were available.
- The tests are committed but unverified. Do not report them as passing until a functioning runner executes them.

## Next

Add a positive registration case for matching `ParamArray` and ByRef metadata with renamed parameters, then test interface-view named `Optional` arguments against renamed implementation parameters through actual invocation. Continue to keep interface contract validation separate from Office-specific adapter behavior.
