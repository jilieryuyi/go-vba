# 2026-12-08 — ByVal array declaration validation

- [x] Reject ordinary ByVal array parameters at shared signature validation.
- [x] Cover both IsArray and explicit Dimensions AST representations.
- [x] Preserve ByRef arrays.
- [x] Preserve the final ByVal Variant ParamArray exception.
- [x] Verify module registration rejects invalid ByVal array procedure signatures.
- [ ] Run focused interpreter tests.
- [ ] Run full Go suite, race detector, and vet.
- [ ] Review Windows and cross-platform CI results.

Implementation: `e7a33852`.
Regression tests: `ef2249f6`.
Devlog: [DEVLOG_2026-12-08_BYVAL_ARRAY_DECLARATION_VALIDATION.md](DEVLOG_2026-12-08_BYVAL_ARRAY_DECLARATION_VALIDATION.md).

Execution remains unverified.
