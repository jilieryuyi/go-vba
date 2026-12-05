# 2026-12-05 — Property accessor family snapshot round trip

## Coverage

Added a regression fixture for one logical indexed default property with three Automation descriptors:

- Property Get
- Property Let
- Property Set / PutRef

The fixture is imported, serialized, and restored. It checks structural equality and then resolves the accessors again through the public lookup methods.

Metadata covered includes:

- Shared DISPID and default-member markers.
- InvokeKind separation.
- Optional indexed argument and typed default value.
- PARAMFLAGS raw bits.
- Distinct Let and Set value parameter types.
- Default Property Get lookup.

The test also checks that a cloned Library owns its accessor slice and parameter defaults independently.

## Commit and validation

- Commit: `172044e17c8c90cb08831fa2c86301635069b1f5`.
- CI/test execution has not been verified for this change.
