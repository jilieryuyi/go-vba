# Development batch — 2026-12-05

## Fixed-length String arrays across UDT storage boundaries

### Changes

- Added `internal/interpreter/fixed_string_udt_array_test.go`.
- Added a module-source regression for a fixed-length String array declared as a UDT field:
  `LSet record.Values(1) = source`.
- Added a module-source regression for a fixed-length String field accessed through an array element of UDT:
  `LSet records(1).Name = source`.
- Both tests execute parsed VBA statements and read back the mutated UDT/array values through public runtime Variant accessors.
- These cases target the metadata path in `udtFieldCell`, `arrayElementCellFromBase`, and `resolveUDTFieldParent`: fixed-width metadata must be preserved when the assignable storage is a UDT field array or a UDT array element.

### Commit

- `3a6c9a0506bdb64aa0851f7b65a6b8058a49f99f`

### Verification

- GitHub Actions returned no push workflow run for this commit when queried.
- No local Go test execution was performed.
- Tests are **added but unverified**; parser acceptance of the exact UDT field-array declaration syntax and runtime behavior must be confirmed by running the focused tests.

### Next

1. Run `go test ./internal/interpreter -run 'FixedLengthString(Array|Field|UDT)' -count=1`.
2. Fix any failure in UDT field-array declaration or l-value metadata propagation.
3. Add RSet parity for UDT field arrays and UDT-array fixed-string fields.
4. Add fixed-string array ByRef parameter coverage and verify that element proxies preserve fixed-width metadata.
5. Add UTF-16 surrogate-boundary behavior tests only after confirming the intended VBA compatibility semantics.
