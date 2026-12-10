# UTF-16 empty-payload preservation across Variant boundaries — 2026-12-10

## Audit finding

The previous change fixed `Variant.Clone`, but the follow-up audit found two remaining shape-collapsing copies in the canonical string API:

- `StringFromUTF16` copied input with `append([]uint16(nil), units...)`, turning allocated-empty input into nil.
- `Variant.TextUTF16` used the same append pattern for returned snapshots, so callers could not observe the preserved allocated-empty shape after construction or cloning.

Both paths now use the shared `cloneUTF16Units` helper. It returns nil for nil input and an independently allocated slice for non-nil input, including zero-length slices.

## Changes

- `StringFromUTF16` now preserves nil/allocated-empty shape while taking ownership of a detached copy.
- `Variant.TextUTF16` now returns an independent copy without collapsing allocated-empty storage.
- Added regressions for allocated-empty construction and repeated accessor snapshots.
- Together with the earlier `Variant.Clone` regression, construction, cloning, and extraction now share one copy contract.

## Validation status

- Changes committed to the default branch.
- GitHub Actions remains non-diagnostic: run `48539601913` reports both Linux and Windows jobs failed, but the GitHub connection returns `steps: null` and no downloadable job logs.
- Do not treat this as a test pass. Focused tests, full tests, race, vet, formatting, and native Windows Automation remain unverified in CI.

## Next

- Continue auditing UTF-16 ownership at all boundaries, especially Automation conversion and nested SAFEARRAY payloads.
- Add explicit nil-versus-allocated-empty shape tests for Automation BSTR round trips and recursive SAFEARRAY cloning.
- Return to cross-project Class ownership and Host Ledger persistence after the UTF-16 boundary invariants are covered.
