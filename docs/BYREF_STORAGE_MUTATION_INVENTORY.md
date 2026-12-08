# ByRef storage mutation inventory

Date: 2026-12-09

This inventory records the mutation surfaces that must participate in any future shared storage protocol. It is intentionally an audit checkpoint, not a claim that the interpreter is already concurrency-safe.

## Confirmed storage paths

| Surface | Current implementation | Mutation / lifecycle behavior | Synchronization implication |
|---|---|---|---|
| Ordinary Environment variable | `internal/interpreter/environment.go`: `variable.assignValue`, `prepareAssignment`, `replaceOwnedValue` | Pure validation/coercion is separated from commit. Commit clones owned object references, swaps `variable.value`, then releases the previous graph; failed releases are retained for retry. | A lock must cover value swap, ownership flags, and pending-cleanup queues as one state transition. |
| Environment ByRef bridge | `internal/interpreter/dispatch_reference.go` | Reads and writes the original variable cell; checks Environment lifecycle and uses `prepareAssignment` for value-aware preflight. | The bridge must share the same lock as ordinary assignment and Environment.Close; an adapter-only mutex is insufficient. |
| Environment teardown | `Environment.Close` in `environment.go` | Marks the Environment closed before callbacks, walks owned cells in reverse declaration order, releases owned values, clears successful cells, retries cleanup, then releases indexed l-value snapshots. | Close and assignment must coordinate at the owner Environment/cell level. Reentrant Release callbacks constrain lock scope and lock ordering. |
| Proxy l-values | `internal/interpreter/lvalue.go` and proxy constructors in the interpreter | `variable.readValue` / `writeValue` delegate to properties, indexed members, default members, UDT fields, or host objects. | Callbacks may re-enter interpreter/host code. Do not hold a broad Environment lock while invoking arbitrary proxy callbacks. Proxy identity must remain stable across reconstructed wrappers. |
| Array declaration mutation | `internal/interpreter/arrays.go` | ReDim/Erase stage detached variable copies, commit through `assignValue`, and compensate committed cells in reverse order when a later write fails. Declaration rank metadata is committed after backing cells succeed. | The protocol must include array value and rank metadata, and preserve statement-level multi-cell commit/rollback semantics. |
| Class-host ByRef staging | `internal/interpreter/class_runtime.go` | Host ByRef arguments are grouped by reference identity and checked for compatible parameter declaration types; closure-backed group values are updated and mirrored into alias cells, then committed to host references with rollback on failure. The alias-cell mirror currently writes `cell.value` directly rather than passing through `assignValue`, because the closure is the shared staging store. | Group state and alias-cell snapshots form one logical storage unit; direct alias-cell writes currently bypass `assignValue`. |
| Temporary argument cleanup | `class_runtime.go` | Temporary ByRef cells may own object references; cleanup retries are retained on the class instance. | Cleanup queues and temporary-cell ownership must be coordinated with disposal and callback reentrancy. |

## Important non-equivalences

- `variable.value` is not the only storage location: proxy callbacks, closure-backed host argument groups, array transactions, and object ownership queues are also state.
- `variable.storageIdentity()` identifies aliases but does not provide synchronization.
- `AutomationReferenceCell` has its own mutex and transaction coordinator. Those locks protect the Automation staging cell, not the interpreter's Environment variable or host object.
- `DispatchReferenceWriteValidator` is a read-only preflight capability. It does not reserve a destination or make a later write atomic.
- `DispatchReferenceWriteLeaseProvider` can protect a host adapter's destination only if its lease and the underlying normal assignment/cleanup paths share the same synchronization boundary.

## Work required before introducing shared locks

1. Finish a repository-wide inventory of every direct write to `variable.value`, every `readValue` / `writeValue` closure, and every mutation of ownership/cleanup metadata. The current scan confirms direct writes in `class_runtime.go` for ByRef initial snapshots, shared staged alias mirrors, and temporary-cell cleanup; Environment assignment/teardown and array detached staging are separately accounted for.
2. Define a storage abstraction that covers value, declared-type metadata, identity, ownership, and pending cleanup obligations without invoking host callbacks under broad locks.
3. Establish lock ordering for Environment, class-instance disposal, array transaction, and host-reference leases.
4. Add reentrancy tests for callbacks that read, assign, close, dispose, and enqueue cleanup while a write is in progress.
5. Only then add per-cell or per-owner synchronization and revision snapshots; do not add an isolated mutex around `DispatchReference.Write`.

## Current boundary

The current implementation improves deterministic ByRef assignment preflight and preserves the existing write/compensation behavior for callbacks that can still fail during commit. Environment and class-instance storage are not claimed to be generally safe for concurrent mutation.

## Focused alias-path regression

`TestHostClassInvocationDuplicateByRefArgumentsShareEnvironmentStorage` exercises the host-facing class invocation path with two typed ByRef parameters backed by the same Environment reference. It verifies immediate alias visibility and consistent returned argument snapshots. This is separate from the language-level duplicate-interface alias test.

## Host ByRef partial publication boundary

Class host invocation commits distinct reference groups sequentially. On a later write failure, it attempts reverse-order restoration, including the failing destination because an adapter may have partially published before returning an error. Commit and compensation errors are now joined so callers can classify every cause with `errors.Is` / `errors.As`. This does **not** make the sequence atomic and does not persist failed restores for automatic retry; a compensation error means the adapter/caller must reconcile the reported destinations. Do not advertise exactly-once or atomic multi-location publication for this legacy path.


## Host storage identity callback safety

`externalPropertyReferenceIdentity` now invokes `HostObjectIdentity()` through a panic boundary. Missing, empty, or panicking providers produce no shared storage identity; the interpreter does not fabricate an alias key. This protects interpreter control flow but does not guarantee alias grouping for a broken provider. Regression: `TestExternalPropertyReferenceIdentityContainsHostIdentityPanic`.

## Staged host ByRef alias revision publication

- Added `variable.publishStagedAliasSnapshot` as the single publication helper for closure-backed host ByRef alias cells.
- The initiating cell is not revision-bumped a second time: `assignValue` has already advanced its revision before invoking the staged write callback.
- Every other alias cell advances its own revision when its local snapshot is mirrored from the shared staged value.
- Regression: `TestVariablePublishStagedAliasSnapshotAdvancesOnlyChangedAliasRevision`.
- This closes a local revision-accounting gap only. It does not make the closure-backed group concurrency-safe or make sequential host write-back atomic.

## P10-4 storage protocol boundary (updated 2026-12-09)

The current code has three distinct coordination domains; they must not be conflated:

1. **Environment dispatch lifecycle lock** (`Environment.dispatchMu`): protects dispatch-reference acquisition/read snapshots, serializes dispatch write leases and write batches, and prevents teardown from racing a leased dispatch write. It does not serialize ordinary interpreter assignments or make every Environment operation concurrent-safe.
2. **Proxy revision identity** (`sharedDispatchRevision`): lets independently reconstructed Host proxy cells observe one revision counter for a Host location. It is version coordination, not a value lock or a Host callback lease.
3. **Class Host ByRef staging group** (`stagedReferenceGroup` in `class_runtime.go`): gives one invocation shared staged-value semantics for repeated references. The alias cells' local snapshots and revisions are updated by `publishStagedAliasSnapshot`; the group itself is not shared across invocations.

Do not solve the remaining gap by holding `dispatchMu` around all `assignValue` callbacks: proxy writes, object AddRef/Release, and Host setters may re-enter interpreter code. A broad lock held across those callbacks can deadlock nested operations. The next implementation must separate callback-free state reservation/publication from callback execution and explicitly represent an in-flight write/cleanup obligation.

The existing Environment batch lease provides an atomic validation/write boundary only for references participating in that dispatch batch. It is not a global transaction over arbitrary VBA assignments, array metadata, class fields, or Host proxy callbacks.


### Typed Host ByRef storage identity

Class Host invocation now uses `hostArgumentStorageIdentity` as the comparable key for preflight type validation, reference snapshot deduplication, and staged alias grouping. The key has separate variants for adapter-declared identity and positional fallback. This removes the prior string-prefix namespace convention and ensures that an adapter identity such as `argument:0` cannot collide with the legacy positional slot zero. Adapter identity is captured once per supplied ByRef parameter and reused throughout that invocation.

The descriptor is invocation-local: it is not a process-wide storage ID, does not establish cross-invocation locking, and does not replace the adapter contract that an identity string must remain stable and uniquely identify one physical location within its intended scope. Tests cover namespace separation, equal-key grouping, distinct adapter locations, and independent legacy references.

### Nested proxy identity comparability (P10-4.2)

The proxy revision registry is keyed by `any`. A top-level `reflect.Type.Comparable()` check is insufficient for comparable structs containing interface fields whose dynamic values may be slices or maps. `EvaluationContext.attachProxyRevision` now recursively validates interface values nested in structs and arrays before inserting an identity into the shared revision map. Invalid paths keep a private revision counter. Regression tests cover slice-backed, deeply map-backed, and valid pointer-backed nested paths. This prevents a map-key panic; it does not establish cross-context identity or synchronize Host values.

A second-level guard now lives inside `sharedProxyRevision` itself, not only in `attachProxyRevision`. This matters because some proxy constructors request counters directly. The registry boundary rejects nested non-comparable identities and returns no shared counter; tests exercise both direct slice-backed and deeply map-backed paths. This keeps the invariant local to the map owner instead of relying on every caller to remember the precondition.

### Host receiver identity lifetime (P10-4.3)

Pointer-backed Host property identities now retain the actual Host object in `externalPointerObjectIdentityKey`, rather than storing only `reflect.Type` plus a numeric pointer address. The context-scoped revision registry can outlive individual proxy cells; retaining the receiver prevents the Go allocator from reusing an address while the old registry key remains reachable, which could otherwise merge a new object with a stale revision counter. Reconstructed cells for the same pointer still compare equal, while distinct Host objects remain distinct. Value-backed/non-comparable receivers continue to require the explicit `HostObjectIdentity` contract.

### External property index value identity coverage (P10-4.4)

Regression coverage now exercises the value-based identity contract used for external indexed-property arguments: cloned arrays and UDTs must produce the same identity; array lower bounds and UDT declaration identities must remain distinguishing inputs; and object values nested directly or recursively inside arrays/UDTs must disable guessed value identity. Object-valued index arguments remain deliberately unsupported for inferred alias grouping unless a future explicit object-identity contract is introduced for argument values. This is a conservative fallback: it avoids merging distinct host storage locations based on unstable or incomplete representations.

### Interface-view receiver canonicalization (P10-4.5)

External property storage identity now unwraps nested `externalInterfaceView` projections before deriving the receiver key. Multiple independently-created interface views over the same Host object therefore resolve to the same underlying receiver identity, while member/type/dispatch/index argument components continue to distinguish different storage locations. A disposed or cyclic view chain fails closed and receives no inferred shared identity. This aligns property alias grouping with VBA `Is` semantics, which already unwraps transparent object identity providers.

### Host adapter identity type scoping (P10-4.6)

Adapter-provided `HostObjectIdentity()` values are now paired with the receiver's concrete Go `reflect.Type` in the external property identity key. This prevents two unrelated Host adapter types that happen to return the same local key string from being grouped into one ByRef storage location. Equal keys remain usable for aliases of the same concrete adapter type; pointer-backed receivers continue to use retained pointer identity.

Regression coverage: `TestExternalPropertyReferenceIdentityScopesAdapterKeyByConcreteType`.
