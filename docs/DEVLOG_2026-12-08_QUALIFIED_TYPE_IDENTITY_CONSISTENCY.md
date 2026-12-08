# Development log — qualified type identity consistency

Date: 2026-12-08

## Change

Aligned the class-runtime type identity comparator with the stricter indexed-property signature validator.

`sameTypeReference` in `internal/interpreter/class_runtime.go` previously compared only the short type name, Object/Variant flags, and fixed-string expression. It now also compares:

- module qualification (`ModuleName`);
- the ordered project-alias path (`ProjectAliases`).

All identifier-like components remain case-insensitive, consistent with VBA naming rules. Alias path order and length remain significant.

This closes a validation gap: class registration and interface/procedure signature matching must not consider two identically named types from different referenced projects or modules interchangeable when indexed-property validation correctly distinguishes them.

## Tests

Added `TestRuntimeTypeReferenceComparisonIncludesQualifiedIdentity` in `internal/interpreter/indexed_property_default_expression_test.go`, covering same qualified type with case differences, different aliases, different modules, and different alias-path lengths.

## Validation

Committed but not executed. The repository's recent GitHub Actions jobs have failed without steps or logs. No gofmt, compile, test, race, or vet success is claimed.

## Commits

- Runtime comparator: `daf78c459268bcb4f64037ea55bd34ce0dc12958`
- Regression test: `c1971bc53b4146721cbc1d7b94c8c573f8762c12`
