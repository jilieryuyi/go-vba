# Development Log — Native Missing ByRef Preflight

Date: 2026-12-08

## Windows native ABI boundary

Added a final validation at the entry to `BuildNativeAutomationDispatchParameters`.

The native builder is callable directly and does not require callers to first invoke the platform-neutral dispatch parameter builder. It therefore now rejects any argument marked Missing that also carries either:
- `ByReference == true`, or
- a non-nil `DispatchReference`.

The check runs before reference identity resolution, caller reads, native cell allocation, or resource registration. A Windows/amd64 regression test verifies that caller storage remains unchanged and no writeback occurs.

This complements the platform-neutral validation; both boundaries independently reject the invalid state.

## Commits

- Native preflight: `35771a9dae082ec37440cdfe035fe3390df369dc`
- Windows regression: `b4ba5c7bee9c6764c69b5db457ac364c9fa1fb6f`

## Validation

No local Windows Go test or formatting run is claimed. GitHub Actions runner allocation has been failing with runner ID 0 and zero test steps. The Windows-specific test is committed but remains unexecuted pending runner availability.
