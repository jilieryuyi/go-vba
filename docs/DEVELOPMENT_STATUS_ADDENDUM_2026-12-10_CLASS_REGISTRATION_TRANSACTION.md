# Development status addendum — Class Module registration transaction

Date: 2026-12-10

## Runtime changes

Class registration previously called ensureOpen and then mutated the class registries without holding a Context operation lease. The batch path also called the public single-class method repeatedly, while its rollback directly removed registry entries. Concurrent registration could therefore race on the maps, and Context.Close could begin teardown after the open check but before publication.

The registration path now has two explicit boundaries:

- `beginOperation` / deferred release keeps Context.Close from completing while a registration operation is in flight. Close admission remains non-blocking and retryable according to the existing lifecycle contract.
- `classRegistrationMu` serializes single-class and batch registration. The batch owns the mutex for its full validate/order/publish/rollback transaction and calls the internal `registerClassModule` implementation to avoid recursively acquiring the mutex.

The public `RegisterClassModule` acquires both protections before delegating to the internal implementation. Batch registration acquires them once for the complete transaction, preserving dependency ordering and preventing another class registration from interleaving between publication and rollback.

## Regression coverage

Added `TestConcurrentClassRegistrationPublishesExactlyOneDefinition`, which starts 24 concurrent attempts to register the same class and verifies exactly one success, 23 duplicate errors, and one entry in each class registry.

The existing late-failure batch rollback regression continues to cover removal of earlier classes when a later Implements validation fails.

## Validation status

Changes and tests are committed to `main`. GitHub Actions has not yet provided executable evidence in the recent runs: Linux and Windows jobs have been failing with `runner_id=0` and zero steps before runner allocation. No Go test, race detector, vet, or Windows Automation pass is claimed for this revision.

## Next work

Audit all other writes and reads of `classes` / `classesByIdentity` to determine whether class registry access outside registration requires the same synchronization boundary. Then apply operation leases to other public registration entry points that publish context-owned state, without holding locks across Host callbacks.
