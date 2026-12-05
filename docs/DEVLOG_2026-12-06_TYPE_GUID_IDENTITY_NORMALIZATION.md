# COM type GUID identity normalization

## Change

A shared `normalizeGUID` helper now normalizes the textual form of both library GUIDs and per-type GUIDs. It trims surrounding whitespace, removes one optional pair of braces, and folds case.

`Identity.Key` still includes Version and LCID. `TypeIdentity.Key` still qualifies a type GUID by its declaring library identity. If a type GUID is absent, the existing name-and-kind fallback remains in place.

## Regression coverage

- Equivalent braced and unbraced per-type GUIDs produce identical keys.
- Different per-type GUIDs remain distinct.
- Same-named fallback types from different libraries remain distinct.
- Earlier library identity tests continue to cover version and LCID separation.

## Commits

- Implementation: `14fdb08d`
- Tests: `3bb84959`
- Development status: updated separately.

## Verification

Pending CI execution. No local Go test execution is claimed.
