# Context.Close final cleanup dependency gate (2026-12-11)

## Changes

- Added a final cross-cutting cleanup dependency check immediately before EvaluationContext transitions to the closed state.
- The final gate takes one atomic registry snapshot, validates registry invariants, and refuses to close while any dependency token remains pending. Error details include deterministic owner/count summaries and wrap ErrHostCleanupPending.
- Added a retry regression that injects an otherwise-unrepresented pending obligation, verifies the first Close remains sealed and retryable, completes the obligation, and verifies the second Close succeeds.

This closes a lifecycle gap: the explicit queue checks protect known cleanup classes, but a future cleanup owner could otherwise register a dependency without being added to the final queue checklist and allow the context to be marked closed prematurely.

## Commits

- 8afcbdfe9dc2d5d8377fa58ee8f01c87b59d7a78 — final dependency gate.
- a12e387e324affa97dd30978d7d1c70b689a0410 — orphaned dependency retry regression.

## Validation

Not run locally. The latest Go 1.23 Actions run must be checked for real job results; no passing claim is made.

## Next

- Check whether any existing cleanup owner legitimately remains pending at successful Close; resolve any surfaced orphan instead of weakening the final gate.
- Run focused Context.Close tests, full Go 1.23 suite, race, vet, and formatting checks.

## CI observation

- Go workflow run 48697999271 (run 22650) for the orphaned-dependency regression commit was retried.
- The retry again reported both Go 1.23 jobs as failed, but the job API returned no step summaries or log URLs; fetching the test job log returned BlobNotFound. The failure cause is therefore unknown and cannot be attributed to source compilation, test assertions, or runner provisioning.
- No test pass is claimed. A runner/logging issue must be resolved before the implementation can be verified.
