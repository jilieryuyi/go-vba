# ByVal numeric parameter Let-coercion — 2026-12-19

- [x] Numeric ByVal parameter initialization now uses MS-VBAL numeric Let-coercion for numeric source and destination kinds.
- [x] Added source-level boundary tests for Long and Integer exact upper endpoints, just-outside upper bounds, and Integer lower bound.
- [x] Out-of-range cases assert VBA error 6; in-range endpoints assert the converted value.
- [x] Reused `internal/interpreter/procedure_test.go`; no additional test file.
- [ ] Focused and full Go test execution pending actionable runner output.
- [ ] Remaining work: all numeric type-pair parameter combinations, Decimal/Currency edge cases, and Property Let value-parameter binding audit.
- Implementation commit: `fcb1a30143807891e04fff29dbe0b5a1e94bc7ea`.
- Test commit: `329d9a4d31f82a7a16df698e926b326533cc7633`.
- This is a targeted protocol correction, not complete parameter coercion or overall protocol conformance.
