# Development plan addendum — ByVal array declaration validation

## P10-RC-14: Enforce array passing constraints at the shared signature boundary

**Status:** implementation and regression tests committed; execution pending.

### Acceptance criteria

- [x] Reject non-ParamArray ByVal array declarations with IsArray or Dimensions.
- [x] Keep ByRef arrays valid.
- [x] Keep final ByVal Variant ParamArray valid.
- [ ] Confirm module/class registration rejects invalid declarations.
- [x] Confirm module registration rejects invalid declarations.
- [ ] Focused and full interpreter test suites pass.

Implementation: `internal/interpreter/argument_parameter_validation.go`.
Tests: `internal/interpreter/argument_parameter_validation_test.go`.
