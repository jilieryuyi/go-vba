# 2026-12-05 — PARAMDESC flags and property accessor families

## PARAMDESC / ELEMDESC

- Added raw `ParamFlags uint16` plus `HasParamFlags` to `Parameter` and `ParameterDescriptor`, preserving the distinction between absent flags and a supplied zero bitset.
- Exposed standard PARAMFLAG constants: FIN, FOUT, FLCID, FRETVAL, FOPT, FHASDEFAULT, and FHASCUSTDATA.
- Import maps FIN/FOUT to DirectionIn/DirectionOut/DirectionInOut; maps FOPT, FHASDEFAULT, FLCID, and FRETVAL to the existing convenience fields. Existing ByReference, Default payload, and IsParamArray metadata remain independent because PARAMFLAG does not fully encode those semantics.
- Unknown PARAMFLAG bits are preserved, not rejected, so future/provider-specific metadata survives import and clone.
- Added regression coverage for IN|OUT, Optional, HasDefault with a concrete default value, LCID, retval, custom-data flag, unknown raw bits, and clone preservation.

## Property accessor families

- Existing `FindPropertyAccessors` and accessor-family consistency checks were extended with explicit duplicate accessor rejection: a property name may not contain multiple Get, Let, or Set descriptors of the same accessor kind.
- Added import tests for a valid Get/Let pair with shared DISPID and index parameter contract, mismatched DISPIDs, and duplicate Get descriptors.
- Existing validation continues to check the setter final value parameter, Get/Let value type compatibility, and shared index-parameter contract.

## Commits

- PARAMDESC model: `3c11c4ea`
- PARAMDESC flag mapping: `3094fa5e`
- PARAMDESC import/clone test: `6f3c5eb1`, unknown-bit preservation test: `e48c6560`
- Duplicate accessor validation: `e46ecff6`
- Property accessor regression tests: `d3d9cad2`

## Verification

- GitHub Actions and source-level validation remain necessary. Previous workflow runs return failed jobs with no steps/log URLs; do not infer that Go tests or gofmt ran, and do not claim a passing suite without a usable run result.
- This session used GitHub source edits and inspection; local `gofmt`, `go test ./...`, and `go vet ./...` were not executed.

## Next

Complete property accessor cross-checks (including explicit external type identities and optional/index argument parity), then add fixture-based import round-trip tests. Keep all COM acquisition outside this host-neutral model and importer.
