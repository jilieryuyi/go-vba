# Public object-bearing Variant Commit outcome coverage

Date: 2026-12-10

## Fixture extension

The external-package public Session integration fixture now supports Commit failure injection and a switch that simulates publication before a Commit error is returned.

## Definitive Commit failure

Added `TestExternalSessionObjectVariantDefinitiveCommitFailureDoesNotPublish`.

The test stages a VBA-mutated object-bearing Variant and returns a definitive Commit error. It asserts the backing UDT remains unchanged, the error is not classified as unknown, and no Rollback is attempted after Commit.

## Unknown Commit outcome

Added `TestExternalSessionObjectVariantUnknownCommitPreservesPublishedObjectGraph`.

The test simulates publication followed by loss of confirmation. It asserts:

- `ErrHostArgumentCommitOutcomeUnknown` and the transport cause remain discoverable.
- Commit is attempted exactly once.
- Rollback is never attempted after Commit.
- The possibly-published updated scalar is visible in the simulated store.
- The nested object identity is preserved.

## Validation

Code and docs are committed. CI result is pending; no passing test claim is made.

## Next

Add object-bearing Variant Stage failure tests for Rollback and Close errors, verify cleanup ownership is retained for retry, and run the focused tests plus full Go 1.23 suite when actionable runner logs are available.


- CI update: Actions run `48546183666` completed with both Go 1.23 jobs failing. GitHub returned `steps: null` and `logs_url: null` for both jobs, so the failure cannot be attributed to compilation or tests. Execution remains unverified; do not report a pass.
