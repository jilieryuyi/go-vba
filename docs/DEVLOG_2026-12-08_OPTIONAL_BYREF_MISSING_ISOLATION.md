# Development Log — Omitted Optional Argument Isolation

Date: 2026-12-08

## Change

Hardened semantic external-argument binding for explicitly omitted Optional parameters.

When an argument is marked Missing, the bound parameter slot now:
- preserves `Missing=true` and the source argument index;
- clears the value payload;
- clears any caller reference supplied by the expression evaluator.

This is important for Optional ByRef parameters. An omitted argument is not an alias to caller storage: the callee must evaluate/use its own missing/default state. Carrying a placeholder reference through the binding descriptor could otherwise let a downstream interpreter or Automation adapter accidentally write back to the caller.

Explicitly supplied values (including explicit nil) retain their value/reference behavior. Required parameters still reject Missing.

## Regression coverage

Updated `TestBindArgumentsPreservesExplicitMissingForOptionalParameter` to use an Optional ByRef parameter and a non-nil caller reference. The test asserts the slot remains Missing, its value and reference are nil, and caller storage is unchanged.

## Commits

- Implementation: `d2d29bef9dfe3d36b4cc4b6f98ef217ebb234853`
- Regression test: `c6d5cc510ccc500ca0fa6dc62f0ee6ab26563077`

## Validation

GitHub Actions has repeatedly failed before runner allocation (runner ID 0, empty job steps). No Go formatting or test pass is claimed. Run gofmt, focused semantic tests, full `go test ./...`, race, vet, and Windows native Automation validation when runners are available.
