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


## Resolved gap — Host named Property Let/Set dispatch
- Host `AssignPropertyWithNamedArguments` final scalar setter value binding is corrected in `ba791445e6a36443fff3c1daea312e8471c62aa4`.
- Property Let and Property Set regressions are present in `internal/interpreter/property_test.go`; see commits `122ad64e8558400f97bd28632f1050011efc09c7` and `4ad352d097e4d4923ce091a717ce85a953073cfc`.
- Optional/Missing permutations, duplicate aliases, and array-valued final setter parameters remain open.

## 2026-12-19 — Host named Property Let/Set scalar value binding

- [x] Corrected `invokeNamedProcedure`: scalar final setter value parameters declared ByRef are excluded from Host reference identity sampling, alias contract checks, lease acquisition, snapshots, staging, and commit.
- [x] Rebound the final value as a local forced-ByVal argument; numeric typed parameters use the existing frame-entry Let-coercion correction.
- [x] Preserved the declared ByRef transaction for preceding index parameters.
- [x] Added consolidated regression in `internal/interpreter/property_test.go`: no callback is made to the final value reference, the index reference is read/written, and the setter's local mutation is observed through Property Get.
- [x] Property Set Host named regression added in `TestHostNamedPropertySetTreatsFinalByRefValueAsByVal`.
- [ ] Optional/missing/named argument permutations and alias collision cases remain open.
- [ ] Array-valued setter value semantics remain open.
- [ ] CI/test execution pending; no pass is claimed.
- Implementation: `ba791445e6a36443fff3c1daea312e8471c62aa4`.
- Regression updates: `e6b1e2aa173ee0c9775da39e808ba94928cb8b74`, `34ec42a2a51c0847605d6790431b1d66b95cfd7d`, `122ad64e8558400f97bd28632f1050011efc09c7`.

## 2026-12-19 — Host named Property Set regression

- [x] Added `TestHostNamedPropertySetTreatsFinalByRefValueAsByVal` to the consolidated `internal/interpreter/property_test.go`.
- [x] Covers Object-valued Property Set with a final declaration marked ByRef: the final Host reference has no reads/writes, the preceding ByRef index updates, and mutation of the local setter value does not overwrite caller storage.
- [ ] Optional/Missing argument layouts, omitted optional indexes, duplicate aliases, and array-valued setter parameters remain open.
- [ ] CI run #25696 (`50507377319`) for this test commit is queued; no execution result is available. No test pass is claimed.



## 2026-12-19 — Host named Optional/Missing setter index layouts

- [x] Added `TestHostNamedPropertyLetOptionalMissingIndexKeepsFinalValueByVal` to `internal/interpreter/property_test.go`.
- [x] Covers omitted Optional index and explicit `Missing` index layouts while supplying the final ByRef scalar value through a Host reference.
- [x] Asserts the Optional index default is applied and the final value reference is never read or written.
- [ ] Reordered named arguments, Optional ByRef index references, duplicate alias collisions, and Property Set Optional permutations remain open.
- [ ] Test execution pending CI runner availability; no pass is claimed.


- [x] Host named Property Let now covers omitted and explicit `Missing` Optional index layouts with a final ByRef scalar value reference; see `TestHostNamedPropertyLetOptionalMissingIndexKeepsFinalValueByVal`.

## 2026-12-19 — Host named Property Set Optional/Missing index layouts

- [x] Added `TestHostNamedPropertySetOptionalMissingIndexKeepsFinalValueByVal` to `internal/interpreter/property_test.go`.
- [x] Covers omitted and explicit `Missing` Optional index layouts for Object-valued Property Set.
- [x] Confirms no reads/writes reach the final ByRef-declared Host value reference and the local setter mutation is stored.
- [ ] Reordered named arguments, Optional ByRef index references, duplicate aliases, and array-valued setter parameters remain open.
- [ ] CI execution pending; no test pass is claimed.


- [x] Host named Property Set ByVal regression now supplies the final value before the index, covering reordered named-argument mapping.

## 2026-12-19 — Optional ByRef and shared Host identity regressions

- [x] Property Set Optional/Missing coverage now also supplies an actual Optional ByRef index after the final value argument and verifies one read/write round trip.
- [x] Added a shared adapter identity case where the final scalar ByVal setter value and preceding ByRef index point at the same Host reference object. Exactly one read/write is expected for the index; the final value must not create a second access.
- [x] Repaired malformed duplicate setup text in the earlier Host Property Let test.
- [ ] Duplicate named aliases and cross-wrapper transaction-domain collision cases remain open.
- [ ] CI still queued; no test execution or pass is claimed.

