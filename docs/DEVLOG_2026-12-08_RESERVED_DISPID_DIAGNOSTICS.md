# Development Log — Reserved DISPID Lookup Diagnostics

Date: 2026-12-08

## Changes

- Improved failed external-member binding diagnostics so DISPID-only queries no longer produce an empty `Type.` member path.
- Error messages now report the actual selectors supplied: optional member name, signed COM DISPID, and Automation invocation kind.
- Added semantic regression coverage for the reserved negative DISPIDs `-1` through `-4`, the valid zero DISPID, and a metadata entry whose numeric field is populated but whose `HasDISPID` flag is false.
- The change preserves signed `int32` DISPID values and continues to distinguish a real DISPID of zero from an absent DISPID.

## Commits

- Diagnostic implementation: `b139a148aa8aa64872e8093271a47ff5a5ee3b35`
- Regression coverage: `876b6a336f10e724c2c396f886326339b5eeab7d`

## Validation

- GitHub Actions execution is pending. Previous runs have failed before runner allocation with empty job step lists and runner ID `0`; those outcomes do not establish source or test correctness.
- No local Go test, formatting, race, vet, or Windows Automation pass is claimed.
