# Development status addendum — 2026-12-10 recovery fencing epoch exhaustion

## Change

Added `TestFileMutationBatchRecoveryFencingEpochRejectsExhaustedCounter`.

The test seeds the durable recovery epoch counter with the maximum unsigned 64-bit value and verifies that:

- acquisition fails with the explicit epoch-exhaustion error;
- the durable high-water counter remains byte-for-byte unchanged;
- no recovery lease ownership marker is published.

This protects the monotonic fencing guarantee from integer wraparound. Reusing epoch zero or an earlier epoch after overflow could allow an old owner to appear current, so exhaustion must fail closed.

## Commit

- `5a08d647341bae8080d3556188cf14083561c5c8` — exhausted fencing epoch regression test.

## Validation

Committed to `main`. The repository's recent GitHub Actions runs have failed with runner allocation unavailable (`runner_id=0`, no job steps). The new test has not been represented as compiled or passing.

## Next

Continue the lease-store audit around durable epoch publication and filesystem failure boundaries. Run the focused lease tests and race detector as soon as Actions can allocate runners; then run the complete platform matrix.
