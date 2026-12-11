# Stable identity for procedure Static cleanup — 2026-12-11

## Finding

The previous source-position comparator still could not distinguish two separately allocated synthetic/generated `ast.ProcedureDeclaration` values with identical names, kinds, spans, Erl lines, access, and Static metadata. Since the context Static registry is keyed by declaration pointer, these entries are distinct even when all declaration metadata compares equal. A Go map iteration tie could therefore remain.

## Change

- Added a monotonically increasing registration sequence for Context-owned procedure Static environments.
- Assign the sequence when `procedureStaticEnvironment` first creates and registers the persistent environment.
- Use the sequence as the final comparator key after declaration metadata, without depending on pointer addresses.
- Share the comparator across `Context.Close` and cleanup diagnostics.
- Remove sequence metadata when its environment alias is removed or successfully closed; reset the registry after successful Context close.
- Added tests for identical synthetic declarations and for sequence assignment/cleanup through the actual registration path.

The sequence represents first persistent Static-environment creation order. It does not alter module- or class-owned Static storage, which use their own registries and lifecycle rules.

## Commits

- `6f5afeeca6385a41f5eb6a5ebf83a5ee049fbaae`: track per-context procedure Static registration sequence.
- `df776dbae0f38a73f56b0fee124f149e359dce03`: use sequence as final stable ordering key.
- `d881ef821ce24b80438829b5ae1ccbe5949a4171`: test identical synthetic declaration ordering.
- `af89a6b8a61e4a636e277ffae64df0bf627fa78a`: test sequence assignment and lifecycle cleanup.

## Validation

No local Go test execution was available in this workflow. GitHub Actions runs observed during this change again failed before runner allocation (`runner_id=0`, zero steps); these runs do not establish a source/test failure or a passing test result.

## Next

- Review the Static-environment alias-removal paths to ensure sequence metadata cannot become orphaned when cleanup succeeds through a shared Environment alias.
- Inspect cleanup diagnostics for any other map-derived ties that affect externally visible order.
