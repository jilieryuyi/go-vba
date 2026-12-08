# Development Log — Enriched COM Argument Diagnostics

Date: 2026-12-08

## Changes

- `FormatAutomationArgumentError` now includes resolved argument name and available metadata (named argument, property value, direction, Optional) while retaining the raw zero-based rgvarg index as the primary identity.
- If no resolved metadata is available, formatting remains backward-compatible and reports only the raw rgvarg index.
- `NewAutomationExceptionHostError` now snapshots the optional `ArgumentDetail` value instead of retaining a caller-owned pointer. This prevents later mutation of the input metadata from silently changing an already-created exception.

## Regression coverage

- Enriched formatting through a wrapped error chain.
- Raw-index-only fallback.
- Constructor snapshot isolation for argument metadata.

## Commits

- Diagnostic formatting: `8bab410fe704952a6e0bf79fee013c84fec06b83`
- Formatting tests: `bdbb056da592141b3cc10dae88fc802efaf15e74`
- Metadata snapshot: `5edac763370eed1922a96ed3cd4c610a0adab323`
- Snapshot test: `1fd6aa542ccc9bd8103af9e42aff3ddad1342380`

## Validation

No local gofmt or Go test run is claimed. CI execution is required to verify compilation and the Windows native Automation path.
