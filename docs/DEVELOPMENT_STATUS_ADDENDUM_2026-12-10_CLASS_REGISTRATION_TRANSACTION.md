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


## Project identity isolation and registry lookup synchronization

A follow-up audit found that `RegisterClassModuleWithIdentity` temporarily overwrote the shared `EvaluationContext.projectIdentity` field before calling the normal registration path. Concurrent identity-qualified registrations could observe or restore each other's temporary values. This is now replaced by an explicit identity parameter passed to the internal registration routine; the context's default project identity is never mutated for a scoped registration.

Batch registration also passes each module's owner identity directly rather than temporarily changing the context field.

The class registry mutex now protects identity/name-index lookups in `ClassDefinitionByIdentity`, `NewClassInstanceByIdentity`, and the legacy name-based constructor lookup. Class construction obtains a Context operation lease after resolving its definition, keeping teardown from racing the constructor and its lifecycle callbacks without holding the registry mutex across callbacks.

Additional regression coverage:
- `TestConcurrentClassRegistrationWithIdentityDoesNotMutateContextIdentity`: concurrent registration under distinct project identities preserves each class's owner and leaves the Context's default identity unchanged.
- `TestClassDefinitionIdentityLookupSynchronizesWithRegistration`: identity lookups run concurrently with registration and verify the final registry contents.

The test cases are committed but remain unverified until Actions can allocate a runner. The remaining audit must inspect all direct registry reads and writes, especially semantic/project bootstrap and class-instance construction paths, and must not add a registry lock around lifecycle callbacks.


## Identity-aware rollback journal

Batch rollback no longer stores only module pointers and reconstructs their owner identities during cleanup. It records an explicit pair of the exact module pointer and project identity for each successful publication. Rollback proceeds in reverse publication order and removes each name/identity index only if it still points to that exact definition (module pointer and owner identity both match).

The late-failure rollback regression now begins with a pre-existing unrelated class. It verifies that the failed batch removes its own earlier publication while preserving the pre-existing class and both indexes, then verifies that the contract can be registered successfully afterward. This protects against future rollback code accidentally deleting unrelated entries.

Validation remains pending because recent Actions runs fail before runner allocation; no test pass is claimed.


## Cross-project class registry read synchronization

The registry audit found additional readers outside the class registration implementation:

- Implements resolution against a referenced project.
- Referenced public interface projection.
- Referenced class construction.

These paths now synchronize reads of the target context's class-name index with classRegistrationMu. Local Implements resolution deliberately avoids relocking when the target is the same context, because the registration caller already owns that lock. Cross-project resolution locks only the target registry for the short map read and releases it before validation or callbacks.

Added TestReferencedClassLookupSynchronizesWithRegistration, which races repeated referenced-class lookup/construction against publication and accepts the legitimate pre-publication not-found result while requiring successful lookup after publication.

This change protects the registry map access; it does not hold the registry mutex across object construction, initialization, disposal, or host callbacks. CI validation is pending for the latest commit.


Cross-project Implements resolution uses a non-blocking target-registry acquisition. The caller already owns its own context's registration lock; waiting on a second context could deadlock when two projects register cross-referencing classes concurrently. If the target registry is busy, registration now returns a retryable validation error instead of waiting or reading an unprotected map. Ordinary referenced-class lookups, which do not already own another context's registration lock, continue to use a short blocking lock around the map read.


## Referenced interface validation before constructor execution

`NewReferencedClassInterface` now resolves and validates that the requested interface is registered and publicly exposed before constructing the implementation object. Previously, an invalid or hidden interface request could run the implementation's `Class_Initialize` and only then fail interface validation. The order is now: acquire target operation lease, read/validate the interface definition under the registry mutex, construct the class, verify implementation compatibility, then create the interface view. The registry mutex is released before construction and user code.

The regression `TestNewReferencedClassInterfaceRejectsUnimplementedOrHiddenContract` now gives the implementation a `Class_Initialize` procedure that raises an error. The expected access-denied result proves the invalid interface request is rejected before constructor code runs. The concurrent referenced-class lookup test also disposes its final successful instance explicitly.

Validation is still pending; the recent Actions jobs have failed before runner allocation (`runner_id=0`, zero steps), so no Go test result is available.


## Retryable cross-project registration contention

Cross-project Implements registration previously surfaced target-registry contention only as a generic interface implementation error. It now also wraps the exported sentinel `ErrClassRegistryBusy`, while retaining `ErrInvalidInterfaceImplementation` for compatibility. Callers can use `errors.Is(err, ErrClassRegistryBusy)` to distinguish transient contention from invalid interface definitions and safely retry after the target registration transaction completes.

Added `TestCrossProjectClassRegistrationBusyErrorIsRetryable`: it deliberately holds the target registry mutex, verifies the attempted registration returns both the retryable sentinel and the legacy interface error classification, verifies no partial publication occurred, then retries the same module after releasing the lock and verifies successful publication. The test closes both contexts after the scenario.

CI still needs to execute this test; previous workflow failures occurred before runner allocation, so this change is not yet runtime-validated.
