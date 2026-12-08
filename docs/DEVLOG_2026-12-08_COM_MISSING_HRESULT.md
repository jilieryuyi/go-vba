# Development Log — Explicit COM Missing HRESULT

Date: 2026-12-08

## Missing argument encoding

Named the COM `DISP_E_PARAMNOTFOUND` HRESULT payload as the exported runtime constant `AutomationDISP_E_PARAMNOTFOUND` and replaced the previous inline numeric literal in VBA Variant to Automation conversion.

The conversion contract is now explicit and tested:
- VBA `Missing()` converts to `VT_ERROR` with exactly `DISP_E_PARAMNOTFOUND` (`0x80020004` as HRESULT bits).
- Converting that Automation value back yields VBA Missing, not an ordinary Error Variant.
- The Windows/amd64 native VARIANTARG builder writes the exact signed HRESULT payload into the VT_ERROR union.

Ordinary `ErrorValue(code)` remains a VT_ERROR carrying its own code; only the exact Missing sentinel is decoded as Missing.

## Commits

- Named HRESULT: `e11417b0fa077a050db976ef15a2a586426634aa`
- Portable round-trip assertion: `9d39644c8770771886f28c579f5da07dd41bf36f`
- Windows native encoding regression: `10fc91161fe5e662fe899d571ed46e5a23d77d07`

## Validation

No local Go formatting or test run is claimed. CI jobs have been failing before runner allocation (runner ID 0, zero steps); this Windows-specific native encoding test remains unexecuted until a Windows runner is available.
