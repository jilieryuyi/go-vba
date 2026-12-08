# Development log — indexed Property accessor type-shape validation

Date: 2026-12-08

## Runtime change

Updated `validateIndexedPropertyAccessorSignatures` in `internal/interpreter/lvalue.go`.

Previously, indexed Property Get/Let/Set compatibility compared type names and array-dimension counts. That could treat distinct declared types as the same property contract when they shared a short name but differed by project alias/module qualification, Object/Variant markers, or fixed-length String constraints. It also accepted array parameters whose dimension bounds differed.

The validator now uses two focused structural comparators:

- `indexedPropertyTypeEquivalent` compares the complete `ast.TypeReference` shape, including case-insensitive type/module/project aliases, Object/Variant flags, and fixed-length expressions.
- `indexedPropertyArrayBoundsEquivalent` compares every dimension's lower and upper expressions structurally.

The Get return type and trailing Let/Set value parameter now use the same complete type comparison. Each corresponding index parameter also uses complete type and bound comparisons.

## Regression coverage

Extended `internal/interpreter/indexed_property_default_expression_test.go` with cases for:

- qualified project aliases and module qualification;
- fixed-length String and Object marker differences;
- matching and mismatching array lower/upper bounds;
- rejecting Let whose value type resolves through a different project alias;
- rejecting Let whose array index parameter has different bounds.

## Validation

Changes are committed but have not been executed in a working Go environment. Recent Actions runs have returned failed jobs with no step summaries or downloadable logs. No gofmt, compile, test, race, or vet pass is claimed.

## Commits

- Runtime: `a06803d55834f72a3f5e2fdb9b8fd3c668120ce1`
- Tests: `fb1901b0de5e9947fcfdfc33fa0ccf5182fe2a74`, corrected parsed-bound fixture `37d78281ce70445f263fcdf4f57ef0da26c1f9f3`
