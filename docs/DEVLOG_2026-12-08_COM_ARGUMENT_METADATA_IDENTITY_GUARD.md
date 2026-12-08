# Development Log — COM Argument Metadata Identity Guard

Date: 2026-12-08

## Problem

`AutomationExceptionInfo` carries both the raw `puArgErr` index and optional resolved argument metadata. The formatter previously trusted the metadata pointer without checking that its `RawIndex` matched the raw index in the exception. A stale or caller-constructed metadata value could therefore label one COM argument slot as another.

## Change

- `FormatAutomationArgumentError` now uses resolved metadata only when `ArgumentDetail.RawIndex` exactly matches the exception's raw `ArgumentIndex`.
- A mismatch falls back to the raw-index-only diagnostic; it is never silently relabeled.
- Added `TestFormatAutomationArgumentErrorIgnoresMismatchedResolvedMetadata` for the mismatch path.

## Compatibility

The raw zero-based `DISPPARAMS.rgvarg` index remains authoritative. This does not reinterpret it as source-order or formal-parameter position and does not alter VBA error-number mapping.

## Verification

The source and regression test are committed. No local `gofmt`, focused test, full test, race, vet, or Windows native Automation pass is claimed. Validate on an actionable Go 1.23 runner.
