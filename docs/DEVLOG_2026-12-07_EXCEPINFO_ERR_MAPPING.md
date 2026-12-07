# 2026-12-07 — Automation EXCEPINFO to VBA Err metadata

## Change

- Added platform-neutral `AutomationExceptionInfo` so a Windows adapter can pass the COM exception payload into the language runtime without importing COM types into the runtime package.
- Preserved `EXCEPINFO.wCode`, `EXCEPINFO.scode`, the original `IDispatch::Invoke` HRESULT, description, source, help file, help context, and the raw `puArgErr` index.
- Added `NewAutomationExceptionHostError` to adapt that payload to the existing `HostError` / `RuntimeError` pipeline.
- VBA error-number precedence is explicit: non-zero `wCode` is authoritative; otherwise the runtime maps non-zero `scode`; if that is absent, it maps the original Invoke HRESULT.
- The original `puArgErr` index is retained as raw COM `rgvarg` order. It is not silently converted to VBA formal-parameter order because the binding metadata needed for that conversion belongs to the adapter invocation frame.

## Regression coverage

- `TestMapExecutionErrorPreservesAutomationExceptionInfo` covers SCODE-over-Invoke precedence, wCode precedence, Invoke-HRESULT fallback, metadata preservation, and `errors.As` access to the raw argument index.
- `TestErrObjectReceivesAutomationExceptionMetadata` verifies the mapped Number, Description, Source, HelpFile, and HelpContext are visible through the interpreter's VBA `Err` object.

## Boundary

This is the portable error representation and mapping contract. It does not claim that the Windows native IDispatch sink already populates every EXCEPINFO field or that `puArgErr` has been translated into a VBA formal argument index. That native adapter integration remains the next step. No Office object model or Go Office kernel dependency is introduced.

## Verification

Changes are committed to `main`. The current GitHub Actions environment has repeatedly returned failed jobs with `steps: null` and `logs_url: null`; no Go command was observed running. The new tests, gofmt, full suite, race detector, vet, and Windows native behavior remain unverified until a runner supplies actual step results.
