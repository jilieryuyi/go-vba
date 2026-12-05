# Distinct nested UDT multidimensional array ByRef storage

## Coverage

Added `TestDistinctNestedUDTMultidimensionalArrayFieldsRemainSeparateByRef`.

The test initializes two different nested UDT fields in one two-dimensional array (bounds 1..1 and -1..0), passes both fields ByRef, forwards them through another procedure, and applies different mutations. It verifies the two original elements independently retain values 3 and 15.

Together with the duplicate-alias regression, this distinguishes two essential reference rules: repeated expressions for one storage location must alias, while different array elements must remain independent.

## Runtime changes

No production code change is made. The test defines the expected storage-identity boundary before any proxy implementation is changed.

## Verification

- Test file: `internal/interpreter/udt_array_multidimensional_distinct_nested_field_byref_test.go`.
- Local Go tests were not executed in this environment.
- GitHub Actions run `47560338663` failed with both jobs reporting no steps; this is not evidence of a Go test failure. Runner execution remains unverified.
