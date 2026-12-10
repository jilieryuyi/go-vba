# Development log — receipt sync failure followed by process termination

Date: 2026-12-11

## Scope

Added a subprocess crash/reopen regression test for the ambiguous receipt-publication boundary.

The child process:

1. Opens a fresh file-backed mutation receipt store.
2. Publishes the first Applying receipt using the normal no-replace hard-link path.
3. Injects a directory-sync error after publication.
4. Confirms Save returns that injected error.
5. Exits immediately with a deliberate process exit code without retrying or cleaning up.

The parent process then:

1. Opens a new store handle after the child has terminated.
2. Loads and validates the already-published Applying receipt.
3. Retries the exact same receipt through the new handle.
4. Verifies the retry performs one directory-sync attempt and does not append a duplicate version.
5. Opens a third independent store handle and verifies the journal still contains exactly version 1.

This tests process termination rather than merely switching store objects within one process. It complements the existing same-process reopen/retry and full WAL/lease/receipt crash-recovery tests.

## Commit

- `591c496` — `test: cover receipt sync failure process exit and reopen retry`

## Validation status

The GitHub Actions run for this commit (`48607592157`) completed with failure in both configured jobs. The job metadata returned no runner name, timestamps, or executed steps, so there is no evidence that Go compilation or tests actually ran. This regression test is committed but is not reported as passing.

## Safety interpretation

A receipt Save error after successful publication is an ambiguous outcome, not proof that the receipt is absent. Recovery must reopen and inspect the journal before deciding what to do. An identical retry should complete the pending directory-sync step without creating a second logical journal version.

This test does not claim power-loss durability on platforms whose directory-sync implementation is explicitly unsupported, nor does it replace the higher-level Host reconciliation rule that prevents replaying an already-applied external mutation.
