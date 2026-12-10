# Registry cross-process mutation fence

Date: 2026-12-10

## Change

Added `TestWALRegistryRejectsCompetingProcessBeforeItCanMutateLedger` to the public WAL-backed operation-registry adapter tests.

The test starts a separate test process while the parent owns the registry. The child attempts to open the public registry API and, if opening unexpectedly succeeds, attempts to reserve an operation. The expected result is the explicit WAL writer-owned error before the child can mutate the ledger. The parent then reads the original operation and verifies it remains Prepared.

This complements the lower-level WAL writer-lease process test by covering the registry entry point and asserting the ledger state is unchanged.

## Validation

GitHub Actions was queued for the code commit. No local Go execution is available in this repository-editing session. Do not treat the test as passing until the Go 1.23 job runs it.

## Commit

- `a973947cb335e8480248dc01de501cbf307fe8b5` — public registry cross-process contention regression.
