# Development plan addendum — default-member omitted arguments (2026-12-20)

## LP-01 / MS-VBAL §§5.6.2–5.6.3

- [x] Audit `DefaultMember.AcceptsArguments` against the AST representation of omitted positional arguments (`ast.MissingExpression`).
- [x] Reject an omitted required positional argument instead of treating the placeholder as a supplied value.
- [x] Accept an explicit omitted positional slot only when it maps to an Optional parameter.
- [x] Accept explicitly omitted named Optional arguments; reject omitted named required arguments and omission placeholders in ParamArray positions.
- [x] Add table-driven semantic regressions to the existing `internal/semantic/project_test.go`; no new test file.
- [ ] Verify parser-produced AST behavior for omitted arguments and run focused semantic tests.
- [ ] Run `go test ./...`, `go vet ./...`, race tests, and Windows native Automation CI.
- [ ] Continue the default-member argument audit for ParamArray expansion, argument ordering, nested implicit conversion, and Object/Variant late binding.

Acceptance: explicit omissions never satisfy required parameters; omission is only accepted in a positional Optional slot. This is incremental clause evidence, not a claim of complete §5.6 coverage or a measured overall protocol percentage.

Implementation commit: `0f678bf4b3b7715b2baf3af2e942cd6f273d606a`.
Regression commit: `1558a63ad1adaad750981ae5f3518f23b8b8bfe2`.


## Follow-up — ParamArray argument boundaries

- [x] Confirmed the existing table-driven suite already covers zero ParamArray arguments, multiple positional elements, and a required argument followed by multiple ParamArray elements.
- [x] Added regression cases for a required argument with an empty ParamArray, named ParamArray rejection, and an omitted placeholder in a ParamArray position.
- [ ] Execute focused semantic tests and full CI; queued GitHub Actions jobs are not treated as passing.
- Test commit: `7afebf310f054ed323b85d8cb6cba45b8721e97f`.
- Tests remain consolidated in `internal/semantic/project_test.go`.


## Clarification — ParamArray positional omission semantics

A prior checklist item described omission placeholders in ParamArray positions as invalid. That statement was too broad and is corrected here:

- Positional `MissingExpression` placeholders inside a ParamArray argument tail are accepted as omitted ParamArray elements; the runtime argument planner skips those elements rather than materializing a Missing value in the resulting array.
- Named arguments remain prohibited for procedures that declare ParamArray, including names for preceding fixed parameters.
- Omission of a required fixed parameter remains invalid; an omitted fixed positional slot is accepted only for Optional parameters.
- Existing semantic cases in `internal/semantic/project_test.go` cover an all-omitted ParamArray, an omission between supplied elements, and an omission after a required fixed argument. Interpreter bridge coverage remains in `internal/interpreter/procedure_paramarray_evaluation_order_test.go`.

This corrects the documentation only; it does not change the already-consistent semantic/runtime behavior. Keep all tests in their existing module test files.
