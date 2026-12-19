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
