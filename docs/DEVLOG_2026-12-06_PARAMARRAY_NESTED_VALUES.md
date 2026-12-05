# ParamArray nested values and object identity

Added `TestParamArrayDeepClonesNestedArraysAndPreservesObjectIdentity`.

The first half creates a nested Variant array, packs it into ParamArray, mutates the source nested array, and verifies the packed nested value remains unchanged. This guards the value-isolation boundary for language-owned arrays.

The second half packs a pointer-backed host object and uses VBA `Is` semantics through `ObjectIs` to verify that the object reference retains its identity. Cloning a Variant container must not clone the referenced object itself.

No production change was necessary: `Variant.Clone` recursively clones nested arrays while retaining object references, and `ParamArray` already routes through that clone behavior.

Commit:
- `b01c6f38` — add nested-array isolation and object-identity regression.

GitHub Actions has not allocated a runner (`runner_id=0`, `steps=0`); no test execution result is claimed.
