# Environment DispatchReference write lease

Date: 2026-12-09

## Problem

The Runtime already supported an optional `DispatchReferenceWriteLeaseProvider`, but Environment-backed interpreter references only implemented lifecycle validation and immediate writes. A Close operation could therefore race the interval between reference validation and the caller-storage write.

## Implementation

- Added an Environment lifecycle `sync.RWMutex` dedicated to dispatch-reference access.
- Reads and lifecycle validation hold a read lock while accessing the declaring scope.
- `BeginDispatchReferenceWrite` acquires and retains that read lock until the lease closes; the lease performs the normal VBA assignment path.
- Direct `DispatchReference.Write` delegates to the lease path.
- `Environment.Close` uses `TryLock` to publish scope expiry exclusively. If a lease is active, Close returns `ErrEnvironmentClosing` immediately rather than blocking. This is intentional: Host callbacks during a leased write may re-enter Close on the same goroutine.
- After scope expiry is published, no new dispatch lease can start. Cleanup callbacks run after releasing the lifecycle lock, preserving the existing reentrant-cleanup guard.

## Contract boundary

This lock protects the dispatch-reference read/write and Environment-close boundary. It does not make general Environment operations thread-safe, does not serialize unrelated assignment paths, and does not provide a transaction across multiple ByRef arguments. Per-cell revision snapshots remain a separate follow-up.

## Regression coverage

- Active lease prevents scope teardown; Close returns `ErrEnvironmentClosing`.
- A write succeeds while its lease is active.
- After lease release, Environment.Close succeeds and the old reference becomes invalid.
- Lease Close is idempotent.
- A Host object Release callback that re-enters Environment.Close during a leased replacement receives ErrEnvironmentClosing immediately; the write completes and teardown can proceed after the lease is released.

## Verification

Implementation: `f2612cd`, `4f57e23`, `63fba21`. Tests: `bb0bfea`.

No Go test, race, vet, or Windows native Automation pass is claimed until a runner returns actual step output.

## Revision and snapshot follow-up

- Each variable now carries an atomic monotonic dispatch revision. A validated assignment attempt increments it before invoking storage callbacks, which errs on the safe side when a callback may have partially mutated storage before returning an error.
- Environment DispatchReference implements the atomic snapshot and version interfaces. The snapshot pairs value and revision under the Environment dispatch read lock.
- A dispatch write lease now holds the Environment dispatch lock exclusively and exposes the revision observed under that lease. Runtime WriteBack already compares this locked revision against the bind-time snapshot, so stale ByRef results are rejected before writing.
- Regression tests cover revision increments, stale WriteBack rejection, and locked revision reads.
- This does not make the entire Environment concurrency-safe; ordinary Environment operations remain subject to the existing single-threaded interpreter contract.
- Implementation commits: `f600058`, `3058629`; tests: `110130a`.


## Lease panic-safety follow-up

- Direct DispatchReference.Write now defers lease release, ensuring the exclusive Environment dispatch lock is released even if a Host/proxy callback panics. Runtime-managed writes already guard callbacks and close acquired leases on their error path.
- Fix commit: `59ab4db`.

## Same-Environment multi-argument ByRef batch lease

- Runtime can now recognize references sharing one storage-domain identity and acquire a single batch write lease for the full ByRef set.
- Environment references share their declaring Environment as the domain. All captured revisions are checked under the exclusive lease before the first write; writes then run under that same lease.
- A failed write triggers reverse-order restoration under the still-held lease. Any failed restoration is retained for the existing explicit compensation retry API.
- Added multi-variable success, stale-version preflight, and compensation retry coverage.
- This does not claim atomicity across unrelated Environments or legacy Host references, nor general Environment thread safety.
- Commits: runtime `d5acf66`, `ba15765`, `043cbe0`, `d30c77d`; interpreter `85487db`; tests `44ad485`, `c80b056`, `ac5f87e`, `830239b`.

## Runtime-level batch lease race regression

- Added a reusable Runtime test fixture implementing the optional shared-domain batch provider and lease contracts.
- Covered successful one-lease publication and the critical race where a destination revision changes during lease acquisition, after the unlocked preflight. The second locked revision check must reject the entire batch before the first write.
- Test commits: `d8f0dfb`, `d02d0bf`, `63cb6e7`.
- CI jobs continue to fail with no reported steps; no compile/test pass is claimed.
