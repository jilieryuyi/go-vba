# 2026-12-17 — Resume and Err test ownership consolidation

## Changes

- Consolidated the exact-statement repeated `Resume` retry regression into `internal/interpreter/gosub_resume_retry_reentry_test.go`, alongside the GoSub retry/re-entry scenarios.
- Consolidated the numbered-line `Err.Erl` repeated-`Resume` GoSub regression into the same test file.
- Removed the standalone `resume_retry_reentry_test.go` and `gosub_repeated_resume_err_erl_reentry_test.go` files after moving their tests.
- Moved the `Err.Clear` / `Error()` lifecycle regressions into `internal/interpreter/err_object_test.go` and removed `err_clear_recovery_lifecycle_test.go`.
- Added a predecessor-statement counter to assert that bare `Resume` retries the failed statement without replaying already completed statements.

## Validation status

- GitHub Actions runs were created for the pushed commits.
- The latest observed run (#49982014037, commit `20504aa5f065fdafd45013b03509b82826153579`) reports both Go test and Windows native Automation jobs as failed, but GitHub returned `steps: null` for both jobs.
- Fetching the job logs returned a missing-log artifact response. No test command output or runner execution evidence is available.
- Therefore, this addendum records code/test changes only; it does **not** claim that focused tests, the full Go suite, race, vet, or Windows native tests passed.

## Next validation gate

Obtain a functioning GitHub Actions runner with actionable step and log output. Run the focused interpreter tests, then the full Go 1.23 Linux quality matrix and Windows native Automation suite. Keep P4 language-semantic coverage work separate from infrastructure validation.


## Procedure end-label integration coverage

- Added `TestParsedProcedureEndLabelIsRegisteredAsARuntimeBranchTarget` to the existing `internal/interpreter/procedure_test.go` module test file.
- The regression exercises lexer output, `ParseModule`, parsed `ProcedureDeclaration.EndLabel`, module registration, runtime GoTo transfer to the end label, and caller continuation.
- Kept the test with the procedure module tests; no new test file was created.
- Validation remains pending until GitHub Actions provides actionable runner step logs; this commit does not claim the test was executed.

- Push-triggered Actions run [#50021954298](https://github.com/jilieryuyi/go-vba/actions/runs/50021954298) for test commit `22c9cdfbc142d510bb97073c119bdcd5fee975d1` completed as failure. Both Go test and Windows native Automation jobs returned empty step lists; no compiler/test output is available, so this is an infrastructure/runner evidence gap rather than a diagnosed source failure.


## 2026-12-17 — ParamArray modifier conformance

- VBA parameter-list rules disallow combining `ParamArray` with an explicit `ByVal` or `ByRef` modifier; the parameter is implicitly passed ByVal. Reference: Microsoft VBA `Sub` / `Function` statement parameter rules.
- Parser modifier collection now remembers whether a passing modifier was explicitly written, independently of the AST's effective passing mode.
- Added diagnostic `PAR218` for all four modifier orders (`ByVal ParamArray`, `ByRef ParamArray`, `ParamArray ByVal`, `ParamArray ByRef`).
- Added valid-form coverage confirming an unadorned `ParamArray values() As Variant` remains implicitly ByVal.
- All parser regressions are grouped in the existing `internal/parser/procedures_test.go`; no test file added.
- CI execution has not yet been confirmed for these commits.


## 2026-12-17 — Reject Optional ParamArray declarations in parser

- Found a parser/semantic validation gap: the parser rejected an Optional parameter before ParamArray, but did not reject Optional on the ParamArray parameter itself. The semantic AST validator already emitted SEM022 for that host-constructed AST case.
- Added parser diagnostic `PAR219` when the ParamArray parameter itself carries the Optional modifier, regardless of modifier order.
- Added regression coverage for both `Optional ParamArray values()` and `ParamArray Optional values()` in the existing `internal/parser/procedures_test.go`.
- No new test file was created. CI validation is pending.


## 2026-12-17 — Property Let/Set ParamArray index arguments

- Microsoft VBA Property Let documentation specifies that ParamArray cannot be the final or only argument in the setter argument list, because the final argument is reserved for the assigned value. Property Set follows the same setter-value convention.
- Corrected parser and semantic parameter-list validation: for Property Let/Set only, ParamArray may occupy the final index-argument slot immediately before the required value parameter. For Sub/Function/Get and other declarations it must remain the final parameter.
- Added parser regression coverage for the valid index-ParamArray/value form and rejection when ParamArray is itself the only/final setter argument. Added a host-AST semantic acceptance test.
- Kept all cases in the existing parser and semantic parameter test files; no new test files.
- CI validation is pending.


## 2026-12-17 — Correct Property ParamArray restriction

- Revisited the previous setter ParamArray change against Microsoft VBA documentation. The dedicated VBA diagnostic reference explicitly says Optional and ParamArray parameters are not permitted in Property procedures. This conflicts with some wording in the individual Property Let/Set syntax pages, so the implementation follows the explicit compiler-diagnostic rule and no longer accepts ParamArray in any Property Get/Let/Set declaration.
- Reverted the prior special-case that allowed ParamArray in the setter index-argument slot.
- Added parser diagnostic PAR220 and semantic diagnostic SEM026 for host-constructed ASTs, with consolidated tests covering all three Property accessor kinds.
- Existing parser and semantic test files were reused; no new test files.
- CI validation is pending.


## 2026-12-17 — Distinguish Property Set value typing from Property Let

- Microsoft Learn's Property-procedure inconsistency diagnostic states that a Property Let value parameter must match the corresponding Property Get return type, while a Property Set value parameter may differ but must be Variant, Object, a class, or a valid object-library type.
- Corrected semantic validation so only Property Let is compared to the Get return type. Property Set now validates its final value parameter as Variant/Object/class/external object type, resolving project class and referenced object types through project scopes.
- Added consolidated semantic tests for differing Get/Set value types, rejection of a scalar Set value, and acceptance of a project class type. Project analysis now passes scopes into property signature validation.
- Existing property-signature test file reused; no new test file. CI validation pending.


## 2026-12-17 — Compare fully qualified types in property signatures

- Property accessor signature comparison previously used only the terminal type name, which could incorrectly equate identically named types from different project references or modules.
- Type-reference equality now includes the ordered project-alias path and module qualifier, in addition to the terminal name, object/Variant flags, and fixed-length String metadata.
- Added consolidated semantic regression cases for qualified index types, Property Let value types, and module-qualified type identity. Existing property-signature test file reused.
- CI validation pending.


## 2026-12-17 — Report Property accessor name conflicts through semantic analysis

- Scope construction previously rejected a property accessor colliding with a variable/procedure/other declaration as ErrDuplicateSymbol, aborting AnalyzeProjectSemantics before diagnostics could be returned.
- Scope grouping now retains one non-property declaration alongside distinct Property Get/Let/Set accessors; ordinary duplicate declarations and duplicate accessor kinds remain rejected.
- Property signature analysis emits SEM033 for collisions with variables, constants, enums, UDTs, events, external declarations, or ordinary procedures.
- Added consolidated tests for scope retention, the property diagnostic, and end-to-end project analysis. Existing scope/property/project-analysis test files reused.
- CI validation pending.


## 2026-12-17 — Align Property name conflicts with the language specification

- Cross-checked the Property declaration static semantics in [MS-VBAL] §5.3.1.7 against Microsoft Learn's Property naming guidance.
- Narrowed SEM033 to the specified conflicts: module variables, constants, enum member names, external procedures, functions/subroutines, and user-defined types.
- Removed unsupported assumptions that an enum type name or event declaration name alone conflicts with a Property name.
- Added enum-member and non-conflicting event regression cases to the existing property-signature test file.
- Validation remains pending; GitHub Actions currently returns failed jobs without step logs.


## 2026-12-17 — Correct Property parameter-list equivalence and ParamArray support

- Aligned Property accessor signature comparison with MS-VBAL §5.3.1.7: corresponding Optional index parameters may differ in default-value presence and value; their names, types, parameter mechanisms, and parameter-list shape must still match.
- Implemented the grammar distinction in §5.3.1.5 / §5.3.1.7: a Property Get ParamArray is the final parameter; for Property Let/Set it is the final index-list element immediately before the required value parameter.
- Removed the blanket parser/semantic rejection of Property ParamArray. A ParamArray in the Let/Set value-parameter position remains invalid.
- Added tests to the existing parser procedures tests and semantic parameter/property signature tests; no new test files.
- CI validation pending; do not interpret test additions as executed tests.
