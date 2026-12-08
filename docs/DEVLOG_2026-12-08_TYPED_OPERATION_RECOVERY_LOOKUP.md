# 2026-12-08 — typed operation recovery lookup

## Changes

Refined the optional Runtime recovery capability to use a typed
`HostArgumentOperationLookup` request instead of four positional arguments.
The request explicitly carries Domain, OperationID, and Fingerprint, reducing
the risk of callers swapping identity fields.

Added stable exported errors:

- `ErrHostArgumentOperationNotFound`
- `ErrHostArgumentOperationFingerprintMismatch`

The reference coordinator wraps these sentinels through its contract fixture
and tests wrong-domain and wrong-fingerprint lookup behavior, along with
context cancellation and all four operation states.

Clarified the adapter conformance document: a Completed status is not a
replayable invocation result. The API still does not persist or return VBA
function return values and ByRef outputs.

## Commits

- `8e0dc9f4472358e40ff8ca8793567341c796594d` — typed lookup request and stable errors.
- `5820a9b527b8106f6b7e8a9257ad95ffaff878dc` — tests use typed request.
- `673b1e4c88c7be020df9d2527a9ee24ae130421b` — fix reference lookup fields.
- `399ac400dfb0ff260b55c0d368866f00a9108362`, `6f23b72c366e61ba4f4dd226e3d14e401e65e9d1` — clarify conformance semantics.

## Validation

No local Go commands were executed. CI results must be inspected; no
formatting, compilation, test, race, vet, or Windows Automation success is
claimed.

## Next

Expose this capability through a caller-facing read-only recovery API, then
specify a versioned result envelope covering return values and ByRef outputs.
