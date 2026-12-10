# Development log — commit evidence sync failure and WAL reconciliation

Date: 2026-12-11

## Scope

Added a subprocess crash/reopen regression test covering the boundary between the immutable Host commit-evidence store and the operation registry WAL.

The child process creates and publishes a Host-authoritative `Committed` evidence envelope, receives an injected directory-sync error after the no-replace link has been published, and exits immediately without retrying.

The parent process then:

1. Opens a new evidence-store instance and loads the evidence by operation identity and fencing epoch.
2. Checks the exact operation, manifest digest, outcome, reference, and result-token binding.
3. Runs the Host evidence verifier.
4. Resolves the WAL operation from `Unknown` to `Committed` using the verified evidence.
5. Checks that the result token and evidence provenance are retained in the committed resolution.
6. Reopens the WAL and verifies that replay reproduces the same terminal resolution.

The test also checks that a second attempt cannot change the terminal WAL state.

## Commits

- `7183c14` — initial subprocess evidence-sync crash/reopen test.
- `a15f903` — fix test comparisons and ensure the WAL is closed exactly once.

## Validation status

GitHub Actions run `48607970223` for the latest commit reported both configured jobs as failed. The job response did not include runner names, timestamps, or executed steps. Therefore this test is committed but not reported as compiled or passing; the available CI metadata does not establish whether the runner executed Go tests.

## Recovery invariant

A post-publication directory-sync error does not prove that Host commit evidence is absent. Recovery must reopen and authenticate the immutable evidence before deciding the operation outcome. A verified `Committed` result can then resolve the registry's `Unknown` state without replaying the Host publication.

The local evidence envelope and checksum establish storage integrity and binding, not Host authority. Only the configured Host verifier authenticates the durable evidence reference.
