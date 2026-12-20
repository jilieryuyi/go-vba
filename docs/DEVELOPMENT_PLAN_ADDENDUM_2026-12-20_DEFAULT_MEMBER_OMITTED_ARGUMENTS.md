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
