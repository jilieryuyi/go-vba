# Development plan addendum — ByRef argument error identity

## P10-RC-13: Preserve lvalue-resolution causes during procedure argument binding

**Status:** implementation and regression committed; execution pending.

### Acceptance criteria

- [x] Returned error continues to wrap `ErrUnsupportedArgument`.
- [x] Returned error also wraps the underlying lvalue-resolution cause.
- [x] Regression verifies both identities through `errors.Is`.
- [ ] Focused interpreter tests pass.
- [ ] Full Go suite, race detector, and vet pass.

Implementation: `internal/interpreter/argument_value_binding.go`.
Tests: `internal/interpreter/procedure_test.go`.
