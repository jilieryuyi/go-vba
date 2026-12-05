# Deterministic interface member binding

## API

Added `InterfaceMemberQuery` with:
- `Name`: optional case-insensitive member name;
- `DISPID`: optional pointer to an exact Automation dispatch identifier;
- `InvokeKind`: optional exact invocation form.

`ResolveInterfaceMemberCandidates` returns all matching declarations. `ResolveInterfaceMember` requires exactly one match and reports missing or ambiguous results.

## Binding semantics

The resolver does not silently choose a derived declaration over a base declaration. If a name appears in multiple interfaces, the caller can narrow the query using DISPID and invocation kind. Every result continues to carry its declaring `TypeIdentity`.

## Property accessor validation

`ValidateInterfaceMemberFamilies` groups entries by declaring interface identity and case-insensitive member name. It verifies that property members use PropertyGet/PropertyPut/PropertyPutRef, methods use InvokeMethod, accessor DISPIDs agree when present, and an accessor invocation kind is not declared twice in one family.

Validation is scoped to a declaring interface. A same-named declaration on a base interface is not merged with a derived declaration, because those declarations may have distinct DISPIDs and dispatch semantics.

## Tests

- Ambiguous same-name lookup is rejected.
- Name + DISPID + InvokeKind selects a unique declaration.
- Property Put accessor selection.
- Valid Get/Put/PutRef family.
- Conflicting DISPIDs and duplicate accessor kinds are rejected.
- Empty and missing queries are rejected.

## Commits

- `aa10d606`: binding API and accessor-family validation.
- `e601fcaa`: regression tests.
- Development status updated separately.

## Verification

Pending GitHub Actions. No local Go test execution is claimed.
