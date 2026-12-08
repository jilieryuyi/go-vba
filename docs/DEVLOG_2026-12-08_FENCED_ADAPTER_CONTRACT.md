# Fenced Host mutation adapter contract hardening

Date: 2026-12-08

## Change

Separated the lease-backed Host mutation adapter contract from the legacy unfenced mutation adapter. `HostArgumentTransactionFencedMutationAdapter` now explicitly requires only authoritative `ObserveMutation` and atomic `ApplyMutationWithFencingEpoch`; it no longer embeds the legacy `HostArgumentTransactionMutationAdapter` interface and therefore does not require a lease-backed integration to expose an unfenced ApplyMutation entry point.

The lease-bound coordinator wrapper remains the ordinary adapter presented to the reconciliation engine, but its ApplyMutation implementation always delegates to ApplyMutationWithFencingEpoch using the captured non-zero owner epoch.

## Regression tests

Added `host_argument_transaction_fenced_mutation_adapter_test.go`:

- `TestFencedMutationAdapterRejectsStaleEpochBeforeApplying`: epoch 2 is accepted, epoch 1 is rejected before the mutation implementation runs, and Host state/high-water epoch remain unchanged.
- `TestFencedMutationAdapterSameEpochRetryIsIdempotent`: a retry with the current epoch converges on ExpectedAfter while producing only one effective Host application.
- Compile-time assertion verifies the test adapter satisfies the narrowed fenced contract.

## Scope

The test adapter is a deterministic contract fixture, not a production Host adapter. Real integrations must implement the epoch high-water update and compare-and-apply atomically in their Host transaction. GoVBA cannot make an external Host implementation safe merely by requiring a Go interface.

## Validation

The source and documentation are committed. Go formatting and test execution remain pending a functioning CI runner; recent GitHub Actions jobs have failed before runner allocation.
