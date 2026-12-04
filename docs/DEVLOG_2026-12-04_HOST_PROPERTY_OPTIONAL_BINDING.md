# 2026-12-04 — Host Property Setter Optional binding

## Implementation

The host-facing `invokePropertySetter` path previously had a small independent branch for omitted Optional indexes: it delegated declaration defaults to `bindOptionalClassProcedureArgument`, but constructed Missing Variant values directly and duplicated the non-Variant/no-default rejection.

It now delegates every omitted Optional index to `bindOptionalClassProcedureArgument`. Source-level Property Let/Set assignment already uses this binder. The two entry points therefore share declaration-default evaluation, Missing Variant handling, and Optional validation.

## Regression test

Added `TestHostIndexedPropertySetterUsesSharedOptionalVariantBinding` in `internal/interpreter/indexed_property_test.go`. It invokes the host API with an omitted Optional Variant index, then verifies that the setter receives Missing and stores its assigned value.

## Commits

- Implementation: `6895d94bd1a7667cd6d79438589ba451470bc128`
- Test: `2c800d8dd0e3142fd1ca5b60ca3aa3fac68e5f92`

## Validation

GitHub Actions run `47348360565` is queued at the time of this log. Earlier runs failed without exposing usable Go test step logs. No passing test result is claimed.
