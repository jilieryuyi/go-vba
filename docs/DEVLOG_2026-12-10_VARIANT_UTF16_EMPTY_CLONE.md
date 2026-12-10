# Variant UTF-16 empty-payload clone preservation — 2026-12-10

## Finding

The canonical VBA String payload is an owned UTF-16 slice. The Automation BSTR path had already introduced `cloneUTF16Units` to preserve the distinction between a nil slice and an allocated-but-empty slice. `Variant.Clone` still used `append([]uint16(nil), payload...)`, which collapses an allocated empty payload to nil.

Although both forms have zero code units, the runtime deliberately preserves this shape as part of its owned-payload contract. A clone must preserve the source representation while detaching mutable storage.

## Change

- Route `Variant.Clone` UTF-16 payload copying through the shared `cloneUTF16Units` helper.
- Add `TestVariantClonePreservesAllocatedEmptyUTF16String`, which constructs an allocated empty UTF-16 string, clones it, and verifies the clone remains allocated and empty.

## Validation

- Source and regression test were committed to `main`.
- GitHub Actions run `48539483927` failed before exposing any job steps or logs. Both Go 1.23 jobs report `steps: null` and no downloadable job logs.
- No claim is made that gofmt, focused tests, the full test suite, race detector, vet, or Windows Automation tests passed. Validation remains blocked by the runner/diagnostic failure.

## Next

- Audit every direct copy of `Variant.textUTF16` and all UTF-16 payload clone paths for nil/empty shape preservation.
- Add shape-preservation coverage for nested Variant arrays and UDT fields, not only scalar Variant.Clone.
- Once Actions exposes actionable diagnostics, run the focused runtime tests first, then the full Linux and Windows suites, race detector, and vet.
