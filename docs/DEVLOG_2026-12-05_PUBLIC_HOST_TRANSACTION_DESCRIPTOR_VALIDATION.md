# 2026-12-05 — Public Host transaction descriptor validation

## Implemented

- Added `DescribeHostArgumentTransactionReference` as an adapter-side preflight helper for the Phase C public transaction descriptor.
- The helper samples the descriptor callback once, validates the coordinator interface and non-empty coordinator identity, trims and validates the transaction domain, and requires a valid opaque location identity/handle.
- Adapter panics during descriptor or coordinator identity callbacks are converted to `ErrInvalidHostArgumentTransaction` while preserving the panic text in the error.
- `NewHostArgumentLocation` now trims identity input and rejects whitespace-only identities and typed-nil opaque handles.
- Added external-package tests for a valid descriptor, missing capability, empty domain, empty coordinator identity, and adapter panic.

## Boundary

This is descriptor construction/validation only. `Session.InvokePublicProcedureWithHostArguments` still does not negotiate or execute multi-location transactions. Existing Lease/versioned/compensation behavior remains the production path. No Office model or storage implementation was added.

## Verification

- Changes committed on `main`.
- No Go tests or gofmt were run in this environment. GitHub Actions has repeatedly failed before runner allocation (`runner_id=0`, `steps=[]`); this is not evidence of a source-level test failure or success.

## Next implementation batch

1. Add the narrow internal runtime bridge for the public descriptor/coordinator/transaction contracts.
2. Negotiate all unique ByRef locations as one coordinator/domain before any Host Read.
3. Preserve compatibility fallback as a whole invocation; add an explicit strict atomicity mode.
4. Route scalar and array values plus array metadata through one transaction snapshot/stage/commit boundary.
5. Add rollback/close error aggregation and end-to-end public Session tests before claiming transaction support.
