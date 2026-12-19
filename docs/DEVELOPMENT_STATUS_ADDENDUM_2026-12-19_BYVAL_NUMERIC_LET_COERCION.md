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

## 2026-12-19 — Property setter value-parameter semantics

- [x] Correct scalar Property Let/Set source invocation: final value parameter is runtime ByVal even when declaration says ByRef; index parameters retain declared ByRef behavior.
- [x] Correct host simple setter invocation to avoid aliasing scalar setter value parameters.
- [x] Apply numeric Let-coercion to forced-ByVal parameter initialization, including source-range validation before rounding.
- [x] Updated the consolidated `internal/interpreter/property_test.go`: scalar caller values stay unchanged on successful and failed setter execution; ByRef index mutations remain visible; Property Set caller object variable remains unchanged.
- [x] Added Double-to-Long overflow boundary regression: error 6 before setter body, no setter state mutation, source Double unchanged.
- [ ] Audit host named-argument property dispatch.
- [ ] Audit array-valued Property Let/Set value parameter semantics separately; existing array ByRef behavior remains provisional and is not claimed conformant.
- [ ] Execute focused tests and full Go test suite; no pass is claimed until CI or another runner produces actionable output.
- Normative reference: MS-VBAL 3.0 §5.3.1.7, https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/d19bfeaa-cca6-43d8-9188-27355b8ee025
- Latest implementation/test commits: `07afe8c`, `06469ed`, `482c737`, `27ec4c2`, `66726a8`, `1883e76`.
- CI run #25684 (`50506917913`) for current HEAD was queued; no steps/logs or pass/fail conclusion available.


## Additional remaining gap
- Host `AssignPropertyWithNamedArguments` dispatch still uses the generic Host procedure binder for its final setter value argument. It has not yet been corrected or validated against §5.3.1.7; the source-level setter and simple Host setter paths are corrected, but Host named-argument dispatch remains open.
