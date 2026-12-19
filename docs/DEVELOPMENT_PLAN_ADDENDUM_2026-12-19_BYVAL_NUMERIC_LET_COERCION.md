# ByVal numeric parameter Let-coercion — 2026-12-19

## Priority
- P0 — LP-01 numeric Let-coercion matrix; LP-03 parameter binding; LP-08 MS-VBAL 3.0 revision alignment.

## Normative basis
- MS-VBAL §5.3.1.10 Parameter Lists: a ByVal parameter defines a local variable whose declared type is the parameter's declared type.
- MS-VBAL §5.5.1.2.1 Let-coercion between numeric types: source range/magnitude is checked before the required conversion/Banker's rounding; out-of-range values raise runtime error 6.
- This is distinct from explicit conversion functions, which have their own semantics.

## Progress
- [x] Route numeric-source to numeric-declared-type ByVal parameter initialization through `runtime.LetCoerceNumeric`.
- [x] Preserve `runtime.Convert` for other source/target combinations; this increment does not redefine String, Boolean, Date, or object parameter coercion.
- [x] Add integration regressions to existing `internal/interpreter/procedure_test.go`: Long/Integer upper endpoints and just-outside values that previously could round into range.
- [x] Assert VBA error number 6 for out-of-range values and successful conversion at exact endpoints.
- [x] Keep procedure/argument cases in the existing procedure module test file; no new test file.
- [ ] Run focused procedure tests and `go test ./...` on an actionable runner.
- [ ] Extend parameter conversion coverage to all numeric source/target pairs, Currency/Decimal boundaries, and Property Let value parameters after auditing their shared call paths.

## Commits
- Implementation: `fcb1a30143807891e04fff29dbe0b5a1e94bc7ea`.
- Regression: `329d9a4d31f82a7a16df698e926b326533cc7633`.

## Exit criteria
This closes one numeric ByVal initialization mismatch only. LP-01/LP-03/LP-08 remain in progress; no overall 100% MS-VBAL coverage or test pass is claimed.

## 2026-12-19 — Property setter value-parameter runtime semantics

### Normative basis
- MS-VBAL 3.0 §5.3.1.7 explicitly states that a Property Let/Set `value-param` always has ByVal runtime semantics, even if the declaration omits the passing mechanism or spells ByRef.
- The index parameters preceding the final value parameter retain their declared passing mechanism.
- This is a language rule, not an optional host compatibility mode.

### Progress
- [x] Source-level scalar Property Let/Set assignment no longer binds the final value parameter to caller storage when declared ByRef.
- [x] Host-facing simple property setter invocation likewise creates a local ByVal value for scalar value parameters declared ByRef.
- [x] Forced-ByVal numeric parameter initialization now uses `runtime.LetCoerceNumeric` for numeric source/target kinds, preserving pre-rounding range checks.
- [x] Update existing consolidated `internal/interpreter/property_test.go` cases: caller scalar values remain unchanged; ByRef index parameters still write through; Property Set object variables are not replaced by local setter writes.
- [x] Add a source-level Property Let Double-to-Long overflow-before-rounding regression; verify the setter body is not entered and caller value is unchanged.
- [ ] Audit host named-argument property dispatch for the same final-value rule.
- [ ] Audit array-valued Property Let/Set value parameters. The current implementation retains a dedicated ByRef array path because its array descriptor/storage semantics need a separate normative review; do not count this as closed.
- [ ] Run focused property/procedure tests and full `go test ./...` on an actionable runner.

### Commits
- Forced-ByVal numeric Let-coercion: `07afe8cfb9b0f45962e8eccf713afb8ee9ac9b00`.
- Source Property Let/Set scalar ByVal semantics: `06469ed6e9ef928b6a36a0a97db644d1716cbb9d`.
- Host property setter scalar ByVal semantics: `482c73736ce74f4ea6f9b0fb657d31b8fce8c9c5`.
- Regression and expectation updates: `27ec4c2cb3f61a3329e97517499d2d4bd6b0e942`, `66726a849f758047420386dbf5b23ab25844b3f3`, `1883e766db866da55a91bc1351cf1a5a32c8381c`.

This closes scalar source-level setter value semantics only. Array-valued setter conformance and complete parameter coercion remain open; overall protocol coverage is not 100%.


## Follow-up audit — Host named-argument property dispatch

- [x] `classInstance.invokeNamedProcedure` ignores the final scalar setter value Reference and creates a local ByVal argument for Property Let/Set.
- [x] Preserves declared ByRef behavior for setter index parameters.
- [x] Added consolidated Property Let and Property Set Host named-argument regressions in `internal/interpreter/property_test.go`.
- [ ] Keep array-valued final setter parameters isolated for their dedicated array semantics review.

## 2026-12-19 — Host named Property Let/Set value binding

### Progress
- [x] Host named-argument Property Let/Set scalar final value parameters declared ByRef are no longer sampled, leased, staged, or written back through the supplied Host reference.
- [x] The final value is rebound as a local forced-ByVal argument; numeric typed initialization therefore follows the same Let-coercion path as other forced-ByVal parameters.
- [x] Earlier index parameters continue to use their declared ByRef references and transaction handling.
- [x] Added regression coverage in the existing consolidated `internal/interpreter/property_test.go`: final Host value reference receives zero reads/writes, ByRef index reference receives one read/write and is updated, and setter stores the mutated local value.
- [x] Add equivalent Property Set Host named-argument coverage in the consolidated property test file.
- [ ] Verify Host omitted/default/optional argument layouts and duplicate aliases around setter value parameter; current coverage now includes omitted and explicit Missing Optional index slots with a final ByRef scalar value reference.
- [ ] Audit array-valued setter value parameters separately; no conformance claim.
- [ ] Run focused and full test suites once an actionable runner is available.

### Commits
- Host named setter implementation: `ba791445e6a36443fff3c1daea312e8471c62aa4`.
- Host named setter regression and follow-up assertions: `e6b1e2aa173ee0c9775da39e808ba94928cb8b74`, `34ec42a2a51c0847605d6790431b1d66b95cfd7d`, `122ad64e8558400f97bd28632f1050011efc09c7`.

This closes only scalar Host named Property Let binding by inspection and regression authoring; runtime test execution remains pending. Overall MS-VBAL protocol coverage is not 100%.

## 2026-12-19 — Host named Property Set regression

- [x] Added Property Set counterpart to the Host named Property Let regression in the existing `internal/interpreter/property_test.go`.
- [x] Regression supplies an Object value through a Host reference declared ByRef, then mutates the setter's local value to Nothing.
- [x] Asserts the preceding ByRef index is written back, the final value Host reference receives no reads/writes, and the stored object value reflects only the local setter mutation.
- [ ] Validate optional/missing/named argument permutations and duplicate aliases; no broad claim from this focused case.
- [ ] Run the focused property test and full test suite when an actionable CI runner is available.



## 2026-12-19 — Host named Optional/Missing setter index layouts

- [x] Added `TestHostNamedPropertyLetOptionalMissingIndexKeepsFinalValueByVal` to the existing `internal/interpreter/property_test.go`.
- [x] Covers an omitted Optional index supplied only by naming the final value parameter, and an explicit Host `Missing` placeholder for the Optional index.
- [x] Both layouts exercise an Optional ByRef index default and a final scalar ByRef setter value supplied with a Host reference; the final value reference must receive zero reads/writes and remain unchanged.
- [ ] Broaden to optional index ByRef reference identity, reordered named arguments, and duplicate alias collision cases.
- [ ] Execute focused and full tests when CI runners become available.

## 2026-12-19 — Host named Property Set Optional/Missing index layouts

- [x] Added `TestHostNamedPropertySetOptionalMissingIndexKeepsFinalValueByVal` to the consolidated `internal/interpreter/property_test.go`.
- [x] Covers omitted Optional index and explicit Host `Missing` index placeholders for Object-valued Property Set.
- [x] Asserts the final ByRef-declared Object value reference is not read or written, while the Optional index default is applied and the setter stores its local Nothing value.
- [ ] Add reordered named-argument permutations and Optional ByRef index references.
- [ ] Audit duplicate aliases and shared Host storage identities across index/value arguments.
- [ ] Run focused and full tests when CI runners become available.


- [x] Reordered the named arguments in the Host Property Set ByVal regression (final value before index) to cover name-based parameter mapping independent of input order.

## 2026-12-19 — Optional ByRef and shared Host identity regressions

- [x] Extended `TestHostNamedPropertySetOptionalMissingIndexKeepsFinalValueByVal` with an actual Optional ByRef index reference, supplied after the final named value.
- [x] Added a shared-reference-identity case: the final setter value's Host Reference points to the same adapter location as the ByRef index, while its supplied value remains the independent Object value.
- [x] Asserts exactly one Host Read/Write pair occurs for the index, proving the final scalar setter value does not trigger a second read/write or participate as a ByRef alias.
- [x] Corrected a malformed duplicate setup fragment in the earlier Host Property Let regression before proceeding.
- [ ] Expand duplicate-name/alias collision and cross-wrapper transaction identity coverage; test execution remains pending.

