# 2026-12-08 — bridge public operation recovery into Runtime

## Changes

Connected the Runtime's optional read-only
`HostArgumentOperationRecoveryCoordinator` capability to the public adapter
recovery contract in `host_argument.go`.

The bridge:
- validates Domain, OperationID, and SHA-256 Fingerprint before callback;
- checks cancellation before entering the adapter;
- calls the existing public `HostArgumentTransactionRecovery` callback through
  the panic-safe recovery helper;
- validates the returned durable resolution;
- maps not-found and fingerprint mismatch to Runtime sentinel errors;
- maps Prepared, CommitDecided, Committed, Aborted, and Unknown into the
  Runtime status model without losing the irreversible CommitDecided state.

Added adapter bridge tests for every state, not-found, fingerprint mismatch,
and cancellation. This is additive; the richer public
`HostArgumentTransactionOperationRequest.Resolve` API remains the authoritative
public recovery path and continues to expose result tokens and abort evidence.

## Commits

- `741f8757523da1e52ea8c1cd55aff0ada4783684` — bridge lookup capability.
- `44bf63f74e2f540fc9cbffcb7cace638ae9a09fa` — add error matching import.
- `80c5a6fa088cca771f2bea2dce7d9eb6307d20ea` — preserve CommitDecided status.
- `61f0adcfc93fb26bc0d5834ccbb4a77f524e4d4f` — map CommitDecided distinctly.
- `a2896874c56018bf0e295f3a6a305bc327db3710` — test state distinction.
- `a6ab287735554c7439764cfd10a6068a812f73e0` — conformance documentation.

## Validation

No local Go commands were executed. CI must be inspected before claiming
formatting, compilation, tests, race, vet, or Windows Automation success.

## Next

Run the complete recovery bridge tests in CI and inspect logs. Then add an
end-to-end Session-level recovery test using the same coordinator descriptor
and the public operation request resolution API.
