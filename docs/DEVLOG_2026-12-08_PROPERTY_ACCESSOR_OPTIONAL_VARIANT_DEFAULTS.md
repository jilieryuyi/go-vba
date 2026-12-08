# Optional Variant ByRef defaults across Property Get, Let, and Set

Date: 2026-12-08

## Change

Added two regression tests:

- `internal/interpreter/property_set_optional_byref_variant_default_test.go`
- `internal/interpreter/property_get_optional_byref_variant_default_test.go`

Together with the previously added Property Let test, the matrix now checks all three accessor kinds. For each accessor, an omitted Optional Variant ByRef parameter with a declared default is mutated locally and must not change caller storage; a supplied variable must retain ByRef aliasing and write-back.

Commits:
- Property Set: `9b7fc8f2194a19f205422664060ebcc2f9f73118`
- Property Get: `4c6cfad9c7aaa0a1298a1ab7ba905d7c653e011f`

## Validation

The new tests have not been compiled or executed. Previous CI runs have not allocated usable runners (jobs report no steps), so no source-level pass/fail conclusion can be drawn.

## Next

Inspect shared argument binding and property accessor invocation for duplicated or inconsistent handling of omitted defaulted ByRef parameters. Add regression coverage for nested accessor forwarding and error exits before changing runtime behavior.
