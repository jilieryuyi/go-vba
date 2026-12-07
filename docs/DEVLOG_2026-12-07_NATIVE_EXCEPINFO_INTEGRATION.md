# 2026-12-07 — Native Invoke and event EXCEPINFO integration

## Native IDispatch::Invoke

- Connected the Windows amd64 native Invoke failure path to the platform-neutral `NewAutomationExceptionHostError` mapping.
- Native EXCEPINFO decoding now writes `WCode` (not the obsolete `Code` field) and converts the native DWORD help context into the runtime's signed storage representation.
- The Invoke HRESULT is always retained. `puArgErr` is marked present only for `DISP_E_TYPEMISMATCH` and `DISP_E_PARAMNOTFOUND`, and is preserved in raw `rgvarg` order.
- Native failures now preserve description, source, help file, help context, SCODE, Invoke HRESULT, and argument index through the typed error chain.
- Added a Windows integration test with a stubbed Invoke syscall to exercise native EXCEPINFO copying, argument index preservation, errors.As access, VBA error classification, and resource-scope closure.

## Native event sink

- Event handler failures now export structured error metadata through COM EXCEPINFO instead of returning description alone.
- The event sink maps Description, Source, HelpFile, HelpContext, and typed Automation WCode/SCODE/Invoke HRESULT when available.
- Added a Windows test that verifies the outgoing EXCEPINFO fields and frees all transferred BSTRs.
- Panic containment remains in place; panic reporting continues to use the existing safe description-only fallback.

## Compatibility and boundaries

- The runtime representation remains platform-neutral; Windows-specific EXCEPINFO layouts and BSTR allocation stay in Windows adapter files.
- `puArgErr` is deliberately not translated to a formal VBA parameter index without the matching invocation metadata frame.
- This work does not claim full WithEvents dispatch-to-interpreter integration; it completes error metadata transport at the native COM boundary.

## Commits

- Native Invoke wiring: `3f626f013c31e037d36d03f9ce04eec888c03111`
- EXCEPINFO WCode assertion correction: `c140d8a5d3fd95c0f68b92c1d20f20771b67193d`
- Event sink EXCEPINFO export: `c613dd307c5b834bdcd534b1252ddafe940350b2`
- Event sink structured metadata test: `5553fb6e7b4cb53dc1c824c1ed76a22fc9e35eeb`
- Native Invoke EXCEPINFO / puArgErr test: `2478a3134fa937a15b565cf8a780496193e0f65f`
- Deferred-fill WCode assertion correction: `ebfd1c9cc729b256413f056f3c7016e958543f43`

## Verification

The latest Actions run observed during this work, `47839529666`, reports both Go 1.23 and Windows native Automation jobs as failed, but GitHub returned `steps: null` and `logs_url: null`. No compiler or test output is available, so neither compilation nor tests are claimed as passing. The current source/test changes require a functioning Go-capable CI runner for validation.
