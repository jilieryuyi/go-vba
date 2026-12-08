# Development status addendum — shared storage coordination boundaries

Date: 2026-12-09

## P10-4 implementation audit

This pass audited the current Environment dispatch-reference and Host ByRef paths before introducing another synchronization primitive.

### Confirmed coordination domains

- `Environment.dispatchMu` serializes dispatch-reference writes and batches against dispatch-reference snapshots and Environment teardown. The lock is intentionally a lifecycle/dispatch transaction boundary, not a universal Environment lock.
- `variable.sharedDispatchRevision` lets proxy cells reconstructed for one Host location share a version counter. It does not protect the Host value itself and does not serialize callbacks.
- `stagedReferenceGroup` in class Host invocation provides per-invocation shared staged storage for repeated ByRef identities. `variable.publishStagedAliasSnapshot` mirrors values to parameter cells and advances sibling alias-local revisions without double-incrementing the initiating cell.

### Important safety constraint

Do not wrap every `assignValue` callback in `Environment.dispatchMu`. Proxy writes, Host property setters, object AddRef/Release, and cleanup callbacks can re-enter interpreter code. Holding a broad Environment lock across arbitrary callbacks can deadlock nested operations, and the existing dispatch write lease itself is not a universal lock for ordinary VBA assignments.

The next shared-storage implementation must define a callback-free reservation/publication protocol and represent in-flight write and cleanup obligations explicitly. It must preserve current reentrancy behavior and lock ordering across Environment teardown, Class disposal, arrays, Host leases, and object cleanup.

### Existing end-to-end coverage

- `TestHostByRefArgumentsWithSameIdentityShareStagedStorage` covers repeated Host ByRef references: one initial read, shared staged mutation, one final write, and matching returned argument snapshots.
- `TestHostByRefArgumentsWithoutIdentityRemainIndependent` ensures the interpreter does not invent aliasing when an adapter supplies no stable identity.
- Environment dispatch-reference tests cover snapshot/revision pairing, stale batch rejection, one batch for multiple variables, compensation, and stable lock ordering.

### Verification boundary

This pass changes the storage protocol inventory/documentation only. It does not claim that Environment-owned cells, arbitrary proxy callbacks, or class staging groups are generally safe for concurrent mutation. The preceding code regression workflow #17909 did not expose usable job logs and both retry attempts failed without actionable step details.

## Next implementation slice

1. Introduce an explicit storage identity descriptor that distinguishes owned cells, proxy locations, and invocation-local staged aliases.
2. Specify which identities are comparable and safe as map keys; reject invalid adapter identities instead of fabricating alias groups.
3. Add focused identity and alias-group tests before introducing synchronization.
4. Design reservation tokens that never hold interpreter locks while invoking Host callbacks.
