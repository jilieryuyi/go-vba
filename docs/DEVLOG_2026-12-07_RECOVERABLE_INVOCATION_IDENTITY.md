# Recoverable VBA invocation identity

## Problem

The durable recovery request API already accepted a caller-supplied OperationID and canonical fingerprint, but the ordinary interpreter Host ByRef invocation path did not receive an operation identity. Its coordinator Begin call therefore could not durably bind the actual VBA procedure invocation to a recovery record. Generating an ID inside GoVBA would be unsafe: a caller retry after a process restart would generate a different ID and could execute the same logical operation twice.

## Implementation

- Added `Session.InvokePublicProcedureWithHostArgumentsOperationContext` and the corresponding `EvaluationContext` API. The caller supplies a stable OperationID before the first attempt.
- Added a metadata-capable variant. Callers provide deterministic canonical metadata for semantic request inputs not represented by procedure identity and target locations. GoVBA copies the byte slice.
- Added optional `HostArgumentOperationCoordinator.BeginOperation`. Legacy coordinators continue to serve the legacy API; the explicit recoverable API refuses a coordinator that cannot accept the operation envelope.
- The operation envelope includes OperationID, SHA-256 fingerprint, operation kind, normalized module/procedure names, and copied canonical metadata.
- Fingerprints bind coordinator identity, transaction domain, procedure identity, sorted unique Host location identities, and metadata. Opaque handles and mutable Host values are excluded.
- Exposed `ComputeHostArgumentInvocationFingerprint` so callers can reconstruct the exact fingerprint and build a durable recovery request after process restart.
- Defined duplicate semantics: a different fingerprint for an existing ID returns `ErrHostArgumentTransactionFingerprintMismatch`; an already reserved/in-progress/completed ID returns `ErrHostArgumentTransactionOperationAlreadyReserved`. Callers must resolve that operation and must not execute the VBA procedure again.
- Existing non-recoverable invocation methods and the original coordinator Begin interface remain source-compatible.

## Regression coverage

- Interpreter test verifies caller OperationID, normalized procedure identity, metadata copy isolation, and fingerprint production.
- Fingerprint test verifies deterministic output and sensitivity to caller metadata and target locations.
- Public Session integration test verifies the operation envelope reaches the external coordinator and that the public fingerprint helper reproduces the exact adapter fingerprint.

## Adapter contract and limitations

The optional BeginOperation implementation must durably reserve the operation identity before exposing a transaction snapshot and enforce single execution ownership. It must persist the ID/fingerprint binding for at least the adapter's retry/recovery retention window. It must never create a second execution owner for a duplicate ID. On duplicate reservation the caller uses the existing Resolve API; GoVBA does not automatically re-run VBA or replay Commit.

This is an opt-in protocol. Existing coordinators that only implement Begin remain valid for the legacy API but cannot claim durable idempotency. The caller is responsible for persisting and reusing OperationID and supplying deterministic metadata that covers business inputs. The fingerprint identifies request semantics and targets; it deliberately excludes mutable Host values and opaque handles.

## Validation

No local Go commands were executed. GitHub Actions must run the new interpreter and public integration tests before this work is considered verified. Do not claim formatting, compilation, race, or test success without runner evidence.

## Recovery capability requirement

Follow-up hardening makes the public `HostArgumentOperationCoordinator` interface embed `HostArgumentTransactionRecovery`. A coordinator cannot opt into the recoverable invocation API by implementing BeginOperation alone: it must also provide restart-time resolution. The public integration fixture now implements both capabilities. This prevents an adapter from accepting durable operation IDs while exposing no way to resolve them after process restart.
