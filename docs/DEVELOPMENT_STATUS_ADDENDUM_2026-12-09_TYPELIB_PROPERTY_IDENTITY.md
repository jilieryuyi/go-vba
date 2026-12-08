# Development status — Type Library-qualified property identity

Date: 2026-12-09

## Change

Indexed external property proxy identity now includes the canonical declaring `typelib.TypeIdentity.Key()`, rather than relying on interface type name alone. This prevents same-named interfaces from unrelated Type Libraries (including colliding member DISPIDs) from sharing a ByRef storage identity.

For legacy or manually constructed bound descriptors with no populated TypeIdentity, the key falls back to LibraryIdentity plus normalized TypeName.

Regression coverage verifies equivalent case-insensitive library GUIDs remain equivalent and distinct libraries remain isolated.

Commits: `2a3708c82042d3f0ebd8f54a80ea21a519a1ec7a`, `15b5bb1379bc964b22133d87c64863cad95321df`.

## Validation

CI jobs in the preceding runs failed while exposing no step metadata or downloadable logs (BlobNotFound). The current change has not been verified by a local Go build or test run. No passing validation is claimed.
