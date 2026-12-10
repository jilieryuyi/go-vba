# Development status addendum — recovery lease durability capabilities

Date: 2026-12-11

## Implemented

The file-backed recovery lease store now exposes a structured durability capability snapshot with atomic no-replace publication, file-content sync, and directory-entry sync fields. Nil and unopened stores report zero values. The directory-entry field is tied to the same platform-aware helper used by the lease implementation.

Receipt Journal and Recovery Lease now expose matching dimensions, making their durability posture comparable without claiming identical storage guarantees.

## Commits

- `ccb5345c18394c2bf237886c753ada587936c712`
- `abaecdeff2cd88036d811d82a405febde08cc176`

## Validation

Not run in this session.

## Next

Add an adapter-facing immutable diagnostic snapshot that captures both stores' reported capabilities and clearly labels them as implementation capabilities rather than verified hardware guarantees.
