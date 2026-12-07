# Development plan addendum — automatic Err clearing

## P10-ER-08: Pin automatic Err.Clear on On Error statements

**Status:** regression committed; execution pending.

- [x] Verify GoTo label clears Err public properties.
- [x] Verify Resume Next clears Err public properties.
- [x] Verify GoTo 0 clears Err public properties.
- [x] Verify Err.Erl resets along with Number, Description, and Source.
- [ ] Focused Go 1.23 test passes.
- [ ] Full tests, race detector, and vet pass.
- [ ] Windows/amd64 integration matrix passes.

Test: `internal/interpreter/err_object_test.go`

Specification: https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/clear-method-visual-basic-for-applications

Code commit: `fd97988f`.
