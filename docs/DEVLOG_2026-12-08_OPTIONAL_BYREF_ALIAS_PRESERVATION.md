# Development Log — Explicit Optional ByRef Alias Preservation

Date: 2026-12-08

## Regression coverage

Added a complementary regression for the Optional ByRef isolation fix:
- An explicitly supplied Optional ByRef argument retains its caller reference and value.
- Mutating the referenced caller storage remains visible through the bound slot.
- Omitting the same Optional ByRef argument produces a Missing slot with no reference and no source argument indices.

Together with the omitted-placeholder regression, this locks down the key distinction: omission creates callee-local missing/default state; explicit supply preserves caller aliasing.

## Commit

- Test: `3c9c0a461a9c319236a786b9216a3278a6e12bf3`

## Validation

No local Go test or formatting run is claimed. GitHub Actions currently fails before runner allocation (runner ID 0, zero steps). Run gofmt, focused semantic tests, full `go test ./...`, race, vet, and Windows native Automation validation when a runner is available.
