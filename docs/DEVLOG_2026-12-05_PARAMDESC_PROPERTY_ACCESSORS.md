# 2026-12-05 — PARAMDESC and qualified property accessor semantics

## PARAMDESC

- Added raw PARAMFLAG bits and a presence bit to Parameter/ParameterDescriptor.
- Exposed FIN/FOUT/FLCID/FRETVAL/FOPT/FHASDEFAULT/FHASCUSTDATA.
- Import maps direction, Optional, HasDefault, LCID, and retval convenience fields. Default payload, ByReference, and ParamArray remain separate metadata.
- Unknown flag bits are preserved. Tests cover IN|OUT, optional/default, LCID/retval/custom-data, unknown bits, and clone behavior.

## Property accessor families

- Duplicate Get/Let/Set entries of the same accessor kind are now rejected.
- Property Get/Let value type comparison checks explicit external Type Library identities, in addition to local alias-resolved types.
- Property index argument parity uses the same identity-aware type comparison.
- Tests cover valid Get/Let family discovery, mismatched DISPIDs, duplicate Get, and external same-name/different-library value and index types.

## Commits

- PARAMDESC model/import: `3c11c4ea`, `3094fa5e`
- PARAMDESC tests: `6f3c5eb1`, `e48c6560`
- Duplicate accessor validation/tests: `e46ecff6`, `d3d9cad2`
- Qualified property type comparison/tests: `b931c3f6`, `fa7e7365`, `3a44c29b`

## Verification

Actions jobs still return failure with no step/log details. Local gofmt, go test, and go vet were not run in this session; no test pass is claimed.

## Next

Add fixture-based import round trips and test property index-parameter identity mismatches across references. Keep COM acquisition separate from the portable model.
