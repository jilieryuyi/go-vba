# Variant cleanup queue append during drain — 2026-12-07

Extended `internal/runtime/variant_cleanup_drain_concurrency_test.go` with `TestVariantCleanupDrainPreservesReferencesRetainedDuringDrain`.

The test blocks the first detached cleanup batch inside a Host lease Release callback, then retains a second owned Variant while the queue is actively draining. It verifies:

- the newly retained reference remains in the live pending queue while the original batch is detached;
- completion of the original drain does not overwrite or lose the concurrently appended reference;
- the second reference is not released prematurely by the active batch;
- a subsequent drain releases the second reference exactly once;
- the final queue and draining flag return to their empty/idle state.

This closes an important queue-lifecycle gap: batch detachment and batch restoration must preserve work enqueued by callbacks or other cleanup paths during an in-flight drain.

Test commit: `c7391a33d61e2313eeb8a1ba17370cade9487850`.

CI status must be checked separately; a successful GitHub API write is not evidence that Go tests passed.
