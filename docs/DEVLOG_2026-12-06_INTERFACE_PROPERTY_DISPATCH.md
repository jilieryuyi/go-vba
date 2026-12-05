# Implements property accessor dispatch — 2026-12-06

## Runtime coverage

Added `internal/interpreter/class_interface_property_test.go`.

### Indexed scalar Property Get/Let

`TestImplementsIndexedPropertyGetAndLetDispatch` registers an interface contract and a private implementation with intentionally different accessor parameter names. It writes and reads the indexed property through an interface-typed variable, using the contract's named index argument (`index:=3`). The setter stores 39 and the getter returns stored value plus index, so the expected result is 42.

This checks:
- Property Let dispatch through an interface view.
- Property Get dispatch through an interface view.
- Contract parameter-name mapping for named indexed property arguments.
- Implementation accessor parameter names can differ from contract names.

### Object Property Get/Set

`TestImplementsObjectPropertySetPreservesReferenceIdentity` assigns a host object through an interface-typed Property Set and reads it back through Property Get. It asserts pointer identity, not merely type or value equality.

This checks:
- Property Set dispatch through Implements.
- Object reference assignment semantics.
- Property Get returning the same object reference.

## Verification

- Test commits: `9f53819d` and `2e89280f`.
- No local Go execution was available.
- CI runs must be inspected for the latest commit; previous workflow failures returned no step/log metadata. Do not mark these tests as passing until runner output is available.

## Next

Add interface property accessor negative cases and ensure incompatible/missing accessors are rejected without class registry mutation. Then test named indexed setter arguments and Property Set argument validation/error mapping.
