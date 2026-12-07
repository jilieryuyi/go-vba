# 2026-12-08 — Err.Source project identity fallback

## Compatibility behavior

Added integration coverage for the VBA `Err.Source` fallback when the source argument to `Err.Raise` is omitted. With a project identity configured, an omitted source resolves to that identity. An explicitly supplied empty source remains empty, and an explicit non-empty source is preserved.

Also covered Host runtime errors without source metadata: the interpreter exposes the configured project identity rather than an empty `Err.Source`.

Tests:
- `TestErrRaiseUsesProjectIdentityOnlyWhenSourceIsOmitted`
- `TestHostRuntimeErrorWithoutSourceUsesProjectIdentity`

Implementation path under test:
- `EvaluationContext.SetProjectIdentity`
- `errObject.InvokeMember("Raise", ...)`
- `EvaluationContext.recordRuntimeError`

## Commits and verification

- `b7019384` — initial regression tests.
- `2f27e977` — invoke test procedures through the public VBA execution path.
- Committed, execution pending. No gofmt, focused/full tests, race, vet, or Windows/amd64 pass is claimed.
