# Development status — cross-set shared storage locking

Date: 2026-12-09

## Runtime contract clarified

The runtime's per-set mutex serializes lifecycle operations only within one set. It cannot coordinate independent sets that contain distinct wrappers for the same caller storage.

The batch adapter contract now explicitly requires:
- all wrappers addressing the same storage domain to return the same comparable batch-domain identity;
- the identity and lock order to remain stable across wrapper instances and Set boundaries;
- BeginBatchWrite to acquire the same underlying exclusive lock for that domain, regardless of which Set or wrapper requested it.

The runtime sorts domains to prevent lock-order cycles inside one multi-domain Set. The adapter's shared domain lock provides exclusion between independent Sets.

## Regression coverage

Added `TestAutomationDispatchReferenceDifferentSetsShareAdapterBatchDomainLock`:
- two independently bound Sets use distinct reference wrappers for the same shared caller storage;
- each Set also participates in a separate second domain, forcing the multi-domain batch path;
- the first Set holds the shared-domain lease while the second Set attempts acquisition;
- both commits complete in serialized order, and the shared domain observes a maximum of one active lease.

The fixture intentionally isolates lock behavior from revision tracking. Revision correctness across wrappers remains a separate adapter contract and must use a domain-wide revision source if advertised.

## Remaining work

- Audit adapters that implement both single-reference and batch leases to ensure they protect the same storage with compatible locks.
- Verify native Automation wrapper identity and lock semantics.
- Run focused tests, race detector, and Windows native Automation integration when CI runners are available.

## Commits

- Cross-set regression test: `82b8cf9516bc1db19d4b28f29c0aaf2fcc5b798c`
- Cross-set lock contract: `01a50d1f8590fd255cb1acb25173d77be7b6b192`
- Fixture isolation correction: `6ac02ee84434ce9dd5fcdd54e7ff522da4ea1b5d`
- Removed unsupported per-wrapper revision field from lock-only fixture: `8f47ad0a45acdd17268094f65afd3c841c289370`
- Plan update: `2500275eef21d961bf09731f49379fd7a4b2be89`

## Validation boundary

No test or race-detector pass is claimed. The new test is committed but awaits execution on a functioning runner.
