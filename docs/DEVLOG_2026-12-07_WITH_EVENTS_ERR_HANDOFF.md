# 2026-12-07 — WithEvents callback errors reach VBA Err

## Change

- Both metadata-aware Automation and legacy value-only WithEvents callback paths now record callback failures into the owning `EvaluationContext` before returning the error to the event source.
- The original callback error is returned unchanged. In particular, a typed `AutomationExceptionError` remains discoverable through `errors.As` and retains its HRESULT/EXCEPINFO cause for the native event sink to serialize into outgoing COM EXCEPINFO.
- Errors raised by the VBA event procedure, failures during argument binding, and failures during synchronous ByRef write-back now consistently update the context's public `Err` state when the callback returns an error.
- The callback lease is still released with defer, and stale/closed generations continue to be ignored before user code runs.

## Regression coverage

- Extended `TestAutomationEventByRefHandlerFailureDoesNotWriteBack` to assert `Err.Number` and `Err.Description` remain readable after the host callback returns the VBA handler failure.
- Existing tests continue to cover synchronous ByRef write-back, rollback, aliased references, callback lifetime, and disposal races.

## Scope

This closes the interpreter-side error-state handoff. It does not change VBA's procedure-level `On Error` semantics or make one `EvaluationContext` generally safe for concurrent arbitrary execution. Host event sources must continue to honor the synchronous callback contract and the adapter's apartment/thread-affinity rules.

## Commits

- Record callback errors in both WithEvents paths: `ca9091be1e57ae47bc346e5b3fa3d148b031f590`
- Assert Err state after event callback failure: `e1ff909b5ebf3add521def9c1d679ed3efb10d74`

## Verification

No successful test execution is claimed. GitHub Actions has repeatedly returned failed jobs with `steps: null` and `logs_url: null`, so actual compiler/test output is unavailable. Run focused interpreter Automation event tests and the full Go/Windows suites when a functioning runner is available.
