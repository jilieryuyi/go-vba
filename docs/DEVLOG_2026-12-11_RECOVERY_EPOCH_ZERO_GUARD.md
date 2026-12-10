# Reject zero persisted recovery fencing epochs

Date: 2026-12-11

- Hardened `CurrentFencingEpoch` and epoch allocation to reject an on-disk eight-byte zero counter. A missing counter still represents the initial high-water value of zero; once a counter file exists, zero is invalid because it is indistinguishable from a rollback/reset to the first epoch.
- Added `TestRecoveryEpochRejectsPersistedZeroHighWater` for both read and acquisition paths. The acquisition case verifies that the invalid counter is not modified and no lease marker is published.
- Commits: `a7c38f8` (implementation), `98a1554` (regression).
- Validation: not run in this session. Do not claim compilation, tests, race, vet, or Windows Automation passed until an initialized runner produces logs.
- Scope: this prevents accidental or adversarial zero-value reset of an existing counter; it does not provide cryptographic rollback detection if an attacker restores an older nonzero counter snapshot.
- Next: add persistence-image tests for epoch counter replacement/rollback and verify that receipt/registry recovery consistently rejects a stale nonzero high-water value after store reopen.
