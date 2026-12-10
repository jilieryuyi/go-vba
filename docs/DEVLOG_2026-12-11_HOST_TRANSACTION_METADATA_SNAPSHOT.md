# Host recoverable transaction metadata snapshot

## Defect

The recoverable invocation path copied `HostArgumentTransactionOperation` by value but passed its `Metadata` byte slice directly to the Host coordinator. A coordinator that modifies the received slice could mutate caller-owned memory. It could also make the bytes observed by the adapter diverge from the immutable metadata snapshot used to calculate the invocation fingerprint.

## Change

Before calculating the fingerprint or calling `BeginOperation`, GoVBA now copies the operation value and deep-copies its `Metadata` byte slice. The fingerprint and adapter call both use this invocation-local snapshot. The runtime contract now explicitly treats the operation and location slices as read-only, call-scoped snapshots; adapters must copy data they retain beyond `BeginOperation`. Opaque Host location handles remain adapter-owned and are not deep-copied.

## Regression

`TestBeginHostArgumentTransactionCopiesCallerOwnedOperationMetadata` uses a coordinator that mutates the metadata slice it receives. It verifies that caller memory remains unchanged and that the fingerprint was computed from the original metadata bytes.

## Validation

The implementation, regression test, and this record are committed to `main`. GitHub Actions status is checked separately; no local test execution is claimed.
