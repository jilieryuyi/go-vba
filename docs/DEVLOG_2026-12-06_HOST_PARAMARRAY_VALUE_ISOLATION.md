# Host ParamArray value isolation — 2026-12-06

## Change

Host-provided ParamArray elements are now cloned after being obtained from either the supplied Variant or a Host reference read. A ParamArray element is a value, not a ByRef channel; the explicit clone establishes a detached Variant snapshot at the Host boundary.

The Host reference may be used as a source for reading the element, but it is not staged for write-back and does not participate in ByRef identity/alias transactions.

## Regression coverage

Added a Host invocation test that supplies a ParamArray element through a Host reference and asserts the call succeeds without any Host write-back.

## Verification

Committed to `main`. CI must execute the Go test job before this change can be reported as passing.
