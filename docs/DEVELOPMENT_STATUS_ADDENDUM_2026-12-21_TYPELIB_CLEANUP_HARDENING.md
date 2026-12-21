# 2026-12-21 — Native type-library metadata cleanup hardening

## Changes

The Windows amd64 native Automation type-library metadata readers now make COM-owned cleanup unconditional after successful acquisition:

- `NativeAutomationTypeLibrary.Metadata` defers `ITypeLib.ReleaseTLibAttr` after validating the TLIBATTR pointer. The release therefore runs even if later documentation lookup or metadata conversion returns early or panics.
- `ITypeLib.GetDocumentation` output BSTRs are released by a defer on both HRESULT failure and success.
- `NativeAutomationTypeInfo.Metadata` applies the same deferred BSTR cleanup to `ITypeInfo.GetDocumentation`, complementing its existing deferred TYPEATTR release.

This change preserves error reporting and the existing native ownership boundary; it does not suppress Vet or change ABI signatures.

## Validation

- Source commits: `35f3afcb792226850c6a8c047daeb4fa37b3be65`, `d01790050793ecff7821b0b475605dbcf28cc76c`.
- Actions run #27089 (ID `50733065563`) was cancelled before jobs ran. No Windows native, Vet/checkptr, Linux, or cross-architecture validation pass is claimed.
- Next: obtain a non-cancelled run and inspect Windows native metadata tests plus Linux full/race/Vet results. Continue the broader COM descriptor/BSTR/VARIANT/SAFEARRAY ownership audit.

