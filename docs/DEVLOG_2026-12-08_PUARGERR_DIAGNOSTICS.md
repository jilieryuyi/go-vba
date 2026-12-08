# Development Log — Resolve COM Argument Errors into Parameter Diagnostics

Date: 2026-12-08

## Change

The native Windows Invoke failure path now resolves `puArgErr` against the exact argument slice supplied in `AutomationInvokeCall.Parameters`. The resulting `AutomationArgumentErrorDetail` is attached to `AutomationExceptionInfo.ArgumentDetail`, preserving raw rgvarg index, argument name, named/property-value flags, direction, and Optional metadata.

The enrichment is deliberately diagnostic-only: it does not rewrite the server's HRESULT, SCODE, VBA error number, or Description. An out-of-range raw index is reported as a secondary diagnostic error rather than guessed into a formal parameter index.

## Tests

Added platform-neutral tests for:
- attaching metadata for a reordered raw DISPPARAMS slot;
- retaining the original VBA error classification and description;
- rejecting an out-of-range raw index;
- leaving non-argument exceptions unchanged.

The Windows EXCEPINFO regression test file also explicitly imports its strings assertion dependency.

## Commits

- Runtime metadata: `d9a620b1696c8a01da1aa92f366cabf76c917cf4`
- Windows Invoke integration: `03b9cc3199fd7f30b6e3df478f2ac3e236888ce7`
- Regression tests: `9719134638c5747c7d6b6b86bc4777bdae6cff59`
- Windows test import verification: `64a5f6706b395a1621b815477b0afac0f56dbf82`

## Validation

No local Go test or gofmt run is claimed. CI must execute both the portable runtime suite and Windows/amd64 native Automation suite before this change is considered verified.
