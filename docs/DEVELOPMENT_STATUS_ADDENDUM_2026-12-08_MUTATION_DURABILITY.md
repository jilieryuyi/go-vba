# Development Status Addendum — Mutation Store Durability (2026-12-08)

## Scope

This change closes a post-publication durability gap shared by the immutable mutation batch manifest and per-mutation receipt journal.

## Findings and fixes

- A manifest or receipt can become visible through its atomic no-replace hard link before the parent-directory sync completes.
- If that sync fails, a retry previously observed the already-visible identical record and returned success without repeating the directory sync.
- The receipt transition helper could also accept a matching visible terminal receipt after an ambiguous Save error without asking the store to finish the durability step.
- Batch reconciliation could load a manifest left visible by a failed sync and start Host mutations without confirming the manifest directory sync.

The implementation now:
- Retries the parent-directory sync for idempotent manifest and receipt saves.
- Delegates idempotent terminal receipt transitions back to the store, allowing durable stores to complete pending sync work.
- Retries the receipt transition durability step before accepting a matching terminal receipt after an ambiguous publication error.
- Confirms manifest durability before replaying a batch, both when a manifest already exists and when the first save returned an ambiguous post-publication error.

## Regression coverage

- Manifest publication followed by injected directory-sync failure and idempotent retry.
- Batch reconciliation confirms manifest durability before the first Host Apply.
- Receipt publication followed by injected directory-sync failure and idempotent retry.
- Terminal receipt transition retry through the public Advance helper.
- Executor-level recovery of an ambiguous terminal receipt publication.

## Commits

- `0e73574b5a9febbab02c63ff6d4082f2d9806049` — retry manifest directory sync after publication.
- `a25ecc03989974f8e92ded72fd5df173a4787a65` — idempotent receipt save retries directory sync.
- `f49c3208ee73f256e93e258f033541a3299aa89a` — retry receipt directory sync on idempotent publication.
- `e155c5aaf5bc29883362cf78e1a7530ad136c713` — terminal receipt transitions delegate idempotent retry to store.
- `2ffb5cbc5fc4a0b940173489e4ee57a73cc2474e` — receipt directory-sync retry regression.
- `7d14eecebd57db8906b9fa0ff6e01a967ac51f6c` — manifest directory-sync retry regression.
- `7dce225528a3f615e45de49f9e79c4c80668f726` — confirm manifest durability before batch replay.
- `deed4a88a98cbb128bd490b7fdab72ae46556c9e` — executor retries ambiguous terminal receipt publication.
- `fecd4f53e0f2477c6c01e5c8a54c586ebcb8a7a9` — retry manifest durability after ambiguous initial save.
- `ebe6e54508793f18f5b76b059a36d44fbb8d4c1c` — executor-level receipt durability regression.
- `f9aa8e5b67aca158b018cc2b9cd17e1995d96806` — batch manifest durability-before-apply regression.

## Validation status

No local Go test execution was performed in this environment. GitHub Actions must execute the test suite before this change can be reported as verified. Runner allocation failures are not test results.
