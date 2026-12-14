# Durable staged-payload recovery fixture

## Scope

Added `TestRecoveryCoordinatorLoadsDurableStagedPayloadAfterRestart` as an integration fixture for the existing file-backed staging store and WAL-backed operation registry.

The test writes an opaque staged payload under the validated operation identity, records the durable CommitDecided state, closes the operation registry, and reconstructs the staging store, registry, and recovery coordinator. The recovery publisher then loads the payload by the original OperationID and Fingerprint; it does not capture the original staging closure or depend on an in-memory payload.

A small test-only Host receipt journal models the adapter's idempotency boundary. It returns the previously persisted result token on retry rather than applying the logical mutation again. The test verifies the recovered Committed resolution and that a second recovery pass does not invoke the publisher again.

## Evidence boundary

This is an integration regression for the durable storage/recovery contracts, not a production Office/COM adapter. The Host receipt journal is a test fixture, not a claim that arbitrary external Host side effects are automatically exactly-once. A production adapter must still serialize a complete versioned payload and enforce the idempotency key at its own mutation boundary.

The test is committed but has not been executed in this environment. Local gofmt, focused tests, full tests, race, vet, and Windows Automation validation remain unverified.
