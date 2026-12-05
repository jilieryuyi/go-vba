# Interface property dispatch and isolation — 2026-12-06

## Added regression coverage

### Multiple interfaces with the same property name

Added `TestImplementsSameNamedPropertiesRemainIsolatedAcrossInterfaces` in `internal/interpreter/class_interface_property_test.go`.

A single concrete class implements `ILeftValue` and `IRightValue`. Both interfaces expose a property named `Value`, while the implementation supplies distinct private accessors:
- `_ILeftValue_Value`
- `_IRightValue_Value`

The test assigns both interface variables from the same concrete instance, writes different values through each interface view, and verifies the values remain isolated. This guards against dispatch accidentally resolving a same-named property from the wrong interface.

### Indexed Property Set

Added `TestImplementsIndexedPropertySetMapsIndexAndValueParameters`.

The interface declares an indexed object Property Get/Set using parameter names `index` and `value`; the private implementation uses `slot`, `position`, and `newChild`. The test assigns an object through the interface's named index argument and verifies the getter returns the exact same object reference.

### Registration contract correction

The Property Set mismatch case was separated from the single-accessor table and now registers a complete Get/Set pair on both sides. The interface's getter and setter use `FirstObject`; the implementation getter uses `FirstObject` but its setter accepts `SecondObject`. The class registration must reject this mismatch without publishing the implementation class.

## Commits

- Multi-interface property isolation: `7c84b255`, fixture refinement `12054a79`.
- Indexed Property Set dispatch: `422bad7a`.
- Property Set registration pair: `866aed25`.

## Verification

The workflow lookup for the latest test commit did not yet return a run. No local Go test execution is claimed. Check Actions again before treating this coverage as verified.

## Next

Continue by auditing interface-view conversion through ByRef/ByVal boundaries and ensuring the interface reference retains the concrete instance identity. Also inspect indexed setter argument mapping and optional index metadata.
