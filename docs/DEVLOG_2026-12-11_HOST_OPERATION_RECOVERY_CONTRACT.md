# Host operation recovery lookup contract

## Scope

This change tightens the contract of the optional `HostArgumentOperationRecoveryCoordinator` capability. It does not claim to implement durable result replay or an interpreter-level recovery command.

## Clarifications

A successful `LookupOperation` must return the exact requested `OperationID` and `Fingerprint`. A record for another operation or fingerprint is a protocol violation, not a successful lookup. Unknown IDs/domains and ID/fingerprint conflicts retain their distinct sentinel errors.

The `outcome-unknown` status is explicitly unresolved. An adapter must not downgrade it to Completed, Aborted, or NotFound merely because it cannot currently determine whether the publication point was crossed.

Lookup remains side-effect-free: it must not reserve, reacquire, or create an execution owner.

## Follow-up

The next implementation step is to expose a GoVBA-level recovery query that validates adapter records against the requested identity, then define durable result persistence/replay separately. Status lookup alone cannot safely reproduce a VBA function return value or ByRef outputs.

## Validation

This is an interface-contract clarification. No local test execution is claimed.
