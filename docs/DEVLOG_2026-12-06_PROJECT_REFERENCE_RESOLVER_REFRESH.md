# Project reference resolver refresh API

## Change

- Added `ProjectReferenceResolver.Refresh` as the explicit lifecycle operation for rebuilding a semantic export snapshot from its owning project's current reference graph.
- Kept existing resolver instances immutable. Refresh returns a new resolver and does not mutate previously published snapshots or their cached Symbol identities.
- Added regression coverage proving that a referenced project's newly-added exported type and a newly-added project reference are invisible to the old resolver and become visible after refresh; repeated refreshes remain valid.
- Added nil-receiver behavior using the existing `ErrNilProject` contract.

## Validation

- Source and test changes were reviewed against the current resolver lifecycle contract.
- Go formatting, focused tests, full tests, race tests, and vet require an allocated Go runner; GitHub Actions runs in this repository have recently failed before exposing executable job steps. Do not interpret this change as test-verified until those commands execute successfully.

## Design note

Callers that cache `ProjectAnalysis` should treat its `References` resolver as part of that analysis snapshot. After changing project references or referenced declarations, rebuild the analysis (or explicitly refresh the resolver when only resolver lookup is needed) rather than expecting an existing snapshot to update in place.
