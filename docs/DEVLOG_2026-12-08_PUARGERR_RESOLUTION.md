# Development Log — puArgErr Resolution Against DISPPARAMS

Date: 2026-12-08

## Implementation

Added `ResolveAutomationArgumentError` and `AutomationArgumentErrorDetail` in `internal/runtime/automation_exception.go`.

The helper resolves COM's `puArgErr` index against the exact `AutomationDispatchParameters.Arguments` slice, which represents native `DISPPARAMS.rgvarg` order. It returns the raw index plus the corresponding parameter name and relevant argument metadata. It deliberately does not reinterpret the index as source order or a one-based formal-parameter position.

An out-of-range native index is reported explicitly. Errors without `puArgErr` metadata return `present=false` without error.

## Tests

Added coverage for:
- Correct resolution against a deliberately non-source-ordered argument slice.
- Out-of-range `puArgErr` rejection.
- Errors that do not carry `puArgErr`.

## Commits

- Implementation: `114d5d15bef380562adce6e76336ac2159c7225a`
- Tests: `e3695113e7526de25ef72b1d202cc1596f68eec5`

## Validation

No local Go test or formatting run is claimed. CI status must be checked independently; prior runner-allocation failures do not constitute source test results.
