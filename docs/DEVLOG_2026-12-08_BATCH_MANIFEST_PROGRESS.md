# Immutable mutation batch manifest integrity and progress lookup

Date: 2026-12-08

## Scope

This continuation closes two gaps after the ordered Host mutation batch reconciler gained immutable manifests:

1. A manifest file must detect accidental or partial corruption rather than relying only on JSON parsing and semantic identity checks.
2. Callers need a read-only way to distinguish an unstarted/partial batch from a fully applied batch or a terminal conflict without treating a sequence of independent Host mutations as one atomic transaction.

## Implementation

- Added a version-1 manifest envelope containing the manifest and SHA-256 checksum of its JSON-encoded body.
- The decoder rejects unknown fields, trailing JSON, unsupported envelope versions, checksum mismatches, and invalid embedded manifests through `ErrHostArgumentTransactionMutationBatchManifestCorrupt`.
- The file-backed store persists the envelope using the existing create-only hard-link publication path.
- Added `LookupHostArgumentTransactionMutationBatchProgress`. It loads the immutable sequence manifest, reads each sequence's durable receipt, and returns ordered receipts plus counts for Applied, Applying, Conflict, and Missing.
- Status is `applied` only when every manifest sequence has an Applied receipt. Any Conflict receipt makes the overall status `conflict`; all other states are `incomplete`.
- Lookup is read-only. Applying receipts remain inconclusive and require fresh Host observation during reconciliation.

## Semantics and limitations

Batch status is a projection over per-mutation receipts. It does not promise cross-mutation atomic rollback. A batch may be incomplete even though earlier mutations have already been applied. A Conflict is terminal for the affected mutation and is surfaced rather than silently replayed.

The manifest checksum detects corruption; it is not an authenticity signature and does not protect against an attacker who can rewrite both the manifest and checksum.

## Regression coverage

- Checksum tampering is rejected with the corruption sentinel.
- Empty receipt journal reports incomplete with every sequence missing.
- A partially completed batch reports incomplete with the correct Applied/Missing counts.
- All Applied receipts report applied.
- A terminal Conflict receipt reports conflict.

## Validation

The source and tests were committed through GitHub's repository API. This workflow did not execute a Go toolchain, so gofmt, compilation, focused tests, full tests, race tests, vet, and Windows native Automation remain unverified. Do not describe this change as test-passing until an Actions runner exposes actual execution logs.

## Next

Prioritize child-process crash/restart coverage between sequence transitions, concurrent manifest create races, and supported-filesystem durability behavior. Then connect the manifest/progress API to the interpreter's real Host ByRef/HostObject mutation boundary without re-executing VBA during recovery.
