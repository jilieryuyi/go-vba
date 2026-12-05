# 2026-12-05 — Public Versioned Host Array capability

## Implemented

- Exposed `HostArrayArgumentReferenceIdentity`; adapters can provide stable ByRef alias identity and a matching `ArrayStorageIdentity` to share array metadata snapshots across wrappers.
- Exposed `VersionedHostArrayArgumentReference` with `ReadArrayWithMetadataAndVersion` and `CompareAndWriteArray`. Value and metadata are converted defensively across the public/internal boundary; read metadata is validated before entering the interpreter.
- Added array-specific adapter composition for base Array metadata + array identity + versioned array CAS. This preserves the runtime interface method sets required for version negotiation rather than wrapping each capability in a decorator that erases the previous method set.
- Added public integration test `TestPublicSessionInvokesProcedureWithVersionedHostArrayByRef`, including `ReDim Preserve`, bounds update, element write, atomic snapshot count, and CAS count.
- Updated `docs/HOST_ADAPTER.md` with the token and failure-atomicity contract.

## Remaining limitation

- Array capabilities are now composable with each other (base metadata + ArrayStorageIdentity + versioned array). Cross-composition of Array with scalar Lease, TransactionIdentity, or Versioned Scalar is not yet implemented. The adapter deliberately does not claim this combination is supported.
- A successful versioned CAS must return a non-empty token; every non-nil error must leave value and metadata unchanged. The interpreter enforces token behavior and relies on the adapter for atomicity.

## Verification

- Code/test/docs are committed to `main`.
- No local Go toolchain available; no local gofmt, compile, unit, race, or vet execution. CI run status must be inspected for runner allocation; pre-runner failures do not validate source.

## Next

1. Compose array capabilities with scalar Identity/Lease/TransactionIdentity without losing any method set.
2. Add public tests for version conflicts, empty tokens, metadata/value mismatch, alias wrappers sharing ArrayStorageIdentity, and rollback after a later staged write fails.
3. Consider exposing public sentinel errors for array version conflicts while keeping error identity stable.
