# Optional ByRef Variant Missing state in Property Let

Date: 2026-12-08

## Change

Added `internal/interpreter/property_let_optional_byref_variant_missing_test.go`.

The regression exercises a Property Let accessor whose index parameter is an Optional Variant passed ByRef, followed by the required assigned value. It verifies all four caller forms:

- Entirely omitted index: `IsMissing(index)` is True.
- Named omission placeholder: `IsMissing(index)` is True.
- Explicit Variant variable containing Empty: `IsMissing(index)` is False.
- Explicit Variant variable containing Nothing: `IsMissing(index)` is False.

This extends the existing Property Get Missing-state matrix into the Property Let setter-dispatch path. It is test coverage only; no runtime behavior was changed.

Commit: `010e9c4b75ba83d49ff23a6581ba41b25a237bdf`.

## Validation

The previous CI retry for run `48008220382` again failed before runner allocation. Both jobs had zero steps and their log endpoints returned BlobNotFound. The new test has not yet been compiled or executed; formatting, focused/full tests, race, vet, and Windows Automation remain unverified.

## Next

Obtain a functioning Go 1.23 runner and execute the new focused test first. If it passes, add equivalent Property Set coverage and then resume broader VBA compatibility work. Do not claim compatibility based on source-only tests.
