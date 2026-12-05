# Property Get/Set contract validation — 2026-12-06

## Defect

Class registration validated that Property Set's assigned-value parameter was a reference-capable type, but it did not compare that value type with the corresponding Property Get return type. As a result, a scalar getter could be paired with an object setter, and unrelated object types could describe the same property.

## Change

Updated `validatePropertyAccessorContracts` in `internal/interpreter/class_runtime.go`:

- Property Set now requires the matching Property Get return type to be Object, a class type, or Variant.
- When neither side is Variant, getter and setter value types must match.
- Variant remains the intentional compatibility escape hatch because it can carry an object reference.
- Property Let keeps its existing exact getter/value type check.

## Regression coverage

Added to `internal/interpreter/class_registration_test.go`:

- `TestRegisterClassModuleRejectsScalarGetterPairedWithPropertySet`
- `TestRegisterClassModuleRejectsMismatchedObjectGetterAndPropertySetTypes`

Both tests assert failed registration does not publish the invalid class. Existing `TestRegisterClassModuleAcceptsVariantGetWithLetAndObjectSet` protects the supported Variant/Get + Object/Set combination.

## Commits

- Runtime fix: `443e91f5`
- Variant recognition correction: `0c6a115e`
- Regression tests: `a07020ae`, `1b1cc7e5`

## Verification

CI run `47550235724` failed for both Go 1.23 jobs, but the API returned no job steps or logs. Failed jobs were re-run. No local Go execution is claimed; test status remains unverified.

## Next

Continue validating interface accessor contracts at registration boundaries, including indexed Property Get/Set signatures and cross-accessor type compatibility. Then inspect type coercion and assignment semantics for interface-typed object references.
