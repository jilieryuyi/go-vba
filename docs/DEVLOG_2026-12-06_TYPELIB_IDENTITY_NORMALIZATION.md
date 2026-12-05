# Type Library GUID identity normalization

## Change

`typelib.Identity.Key` now treats optional surrounding braces as presentation syntax and normalizes GUID case. The version and LCID components remain unchanged and continue to participate in the key.

## Compatibility

- Braced and unbraced representations of the same GUID resolve to the same registered library.
- GUID case differences do not create duplicate identities.
- Different versions and LCIDs remain distinct registrations.
- This is intentionally a conservative normalization; it does not rewrite version or LCID values.

## Regression coverage

- Identity key equivalence for braced/unbraced GUIDs and case differences.
- Identity key distinction for different versions and LCIDs.
- Registry load using an unbraced GUID after registration with a braced GUID.

## Commits

- Implementation: `10c607da`
- Tests: `bfed0910`
- Development status: `9eb237c1`

## Verification

Pending CI execution. No local Go test execution is claimed.
