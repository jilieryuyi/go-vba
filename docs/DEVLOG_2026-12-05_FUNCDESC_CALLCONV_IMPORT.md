# 2026-12-05 — FUNCDESC calling-convention normalization

## Change

- `ImportLibrary` now derives the normalized `CallingConvention` from `CallingConventionCode` when the host descriptor provides the raw CALLCONV value but no normalized value.
- Known portable CALLCONV values 0–9 are mapped to the corresponding model constants.
- The raw numeric code and `HasCallingConventionCode` flag remain intact.
- Explicit normalized metadata takes precedence; unknown numeric values are preserved without guessing.

## Regression coverage

- Table-driven coverage for all ten known CALLCONV values.
- Explicit normalized value precedence over the raw code.
- Unknown raw value preservation.

## Commits and validation

- Importer: `190fe99a1919a7ce4736282cb6c787cdf62581c3`.
- Tests: `e0b50c8a638d3b2ae379b5020e71369a1a5d492f`.
- GitHub Actions currently fails before allocating a runner (`runner_id=0`, no steps). Tests are not verified and no pass is claimed.
