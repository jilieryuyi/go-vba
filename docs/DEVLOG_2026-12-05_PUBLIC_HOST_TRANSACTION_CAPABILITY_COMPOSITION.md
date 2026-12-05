# 2026-12-05 — Public Host transaction adapter capability composition

## Implementation

- Extended the public govba Host ByRef bridge so a reference that supplies a transaction descriptor can also expose exactly one of the existing optional scalar capabilities: invocation lease, optimistic versioned read/write, or transaction-domain identity.
- Added narrow composition wrappers that preserve the cached transaction descriptor and canonical ByRef identity while forwarding the selected capability to the original adapter.
- Removed the previous blanket rejection for each of those three single-capability combinations. A transaction descriptor combined with more than one of these optional capabilities is still rejected explicitly; the bridge does not advertise capabilities it cannot safely preserve.
- Kept array references on their existing separate adapter path. Transaction descriptors combined with Host array references remain unsupported and are rejected before invocation.

## Regression coverage

- Replaced the old rejection test with positive adapter tests for transaction + lease, transaction + versioned scalar reference, and transaction + transaction identity.
- Each case asserts that the adapted reference still exposes both the transaction descriptor and canonical ArgumentReferenceIdentity, and that the optional capability remains callable.
- Existing descriptor caching and panic-conversion tests remain in place.

## Verification

- Changes were committed directly to main.
- No local Go 1.23 toolchain was available in this execution environment; gofmt, targeted tests, go test ./..., and go vet ./... were not run and are not claimed to pass.
- The repository's recent Actions failures have repeatedly occurred before runner allocation (steps=[] / no logs). Recheck the actual runner and executed steps before treating CI as a source-level result.

## Next

- Extend composition to simultaneous lease + versioned scalar capabilities while preserving the shared transaction-identity check.
- Then design a distinct combined array-transaction contract rather than silently routing array references through the scalar transaction bridge.

## Follow-up implementation — simultaneous capability composition

- Removed the one-capability-at-a-time restriction for scalar Host transaction references.
- The public bridge now composes lease, versioned scalar read/write, and transaction identity as independent interface wrappers around the cached transaction descriptor adapter.
- Each wrapper embeds the runtime argument-reference interface, preserving all previously composed optional methods in its method set. This avoids the Go interface-promotion trap where embedding the concrete transaction adapter would hide optional methods stored beneath it.
- Added a regression test in which one external Host reference exposes the transaction descriptor and all three optional capabilities simultaneously. The test checks the descriptor, canonical argument identity, lease acquisition, versioned read/compare-and-write, and transaction identity.
- Host array references with transaction descriptors remain explicitly rejected; their combined storage contract needs a dedicated atomic value + metadata transaction design.
