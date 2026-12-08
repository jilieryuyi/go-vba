# Development log — procedure-to-Host UDT ByRef forwarding

Date: 2026-12-08

## Change

Added `TestHostDefaultMemberUDTByRefReferencesSurviveProcedureForwarding`.

The test starts with two assignable UDT-backed locations in the caller:

- `record.Count` — scalar UDT field;
- `record.Items(0)` — array element held by a UDT field.

Both are passed ByRef into a VBA procedure. That procedure forwards its ByRef parameters as arguments to a Host default-member invocation. The Host adapter writes through the received references.

Assertions verify that the Host receives two non-nil references, the scalar and array-element writes reach the original caller UDT storage, and the default-member result is assigned. This covers the chain caller UDT l-value → procedure ByRef parameter alias → Host default-member ByRef argument.

## Commits

- Regression: `4bf34496d54ace42398316c55f7692a3562936aa`.
- Comment placement cleanup: `a8d3f68fef183737f37c0093a7d988a4a273695c`.

## Validation

The latest workflow query did not return a run for the comment-only cleanup commit. The preceding test commit's Actions run #16916 failed both Go 1.23 jobs with `steps=null` and `logs_url=null`. A local clone/test attempt was blocked because this environment could not resolve github.com. Formatting, compilation, focused/full tests, race, vet, and Windows Automation remain unverified.

## Next

1. Restore an Actions runner that starts actual job steps, then run the focused Host ByRef tests and full matrix.
2. Continue auditing ByRef alias lifetime and nested UDT parent replacement under procedure activation unwind.
3. Resume combined WAL/manifest/receipt recovery once execution validation is available.
