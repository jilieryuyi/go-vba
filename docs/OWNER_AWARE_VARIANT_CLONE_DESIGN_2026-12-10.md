# Owner-aware Variant clone boundary — 2026-12-10

## Findings from runtime clone tracing

The generic ownership boundary is centralized in `internal/runtime/variant.go`:

- `ObjectReferenceOwner` exposes only `RetainObjectReference()`; it has no owner argument.
- `CloneOwnedObjectReferences` recursively clones arrays/UDTs and, for each object implementing `ObjectReferenceOwner`, calls that unqualified method.
- The resulting Variant leaf stores the returned lease in `objectLease` and marks `objectOwned=true`.
- `CloseOwnedObjectReferences` releases those leaves and retains failed releases for retry.
- `Variant.Clone` intentionally copies Host object identity but clears `objectLease` and `objectOwned`; it is not an owned-reference clone.

This confirms that an owner-aware lease cannot be implemented solely inside `classInstance`: the current runtime API does not tell the object which Context/Environment is receiving the clone.

## Required API shape

Introduce a separate optional capability rather than changing the existing compatibility contract:

```go
type ObjectReferenceOwnerID interface {
    RetainObjectReferenceFor(owner ObjectReferenceOwner) (ObjectReferenceLease, error)
}

type ObjectReferenceOwner interface {
    RetainObjectReference() (ObjectReferenceLease, error)
}
```

The concrete type and naming are subject to package-level API review. The important semantics are:

- Existing implementations of `ObjectReferenceOwner` remain source-compatible.
- Owner-aware implementations receive a stable, comparable owner token, not a raw mutable Context pointer hidden in an interface.
- A clone operation without an owner continues to use the legacy method.
- A clone operation with an owner prefers the owner-aware capability and falls back to the legacy method only for objects that do not implement it.
- The owner token must have a defined lifetime and a deterministic close/release hook.
- Each successful owner-aware retain produces an ordinary independently retryable `ObjectReferenceLease`; failed partial acquisitions remain in the clone transaction rollback journal.

## Clone API propagation

Add an explicit owner-aware clone entry point, for example `CloneOwnedObjectReferencesFor(value, owner)`, and keep `CloneOwnedObjectReferences(value)` unchanged for compatibility.

The new clone function must reuse the existing recursive transaction/rollback implementation; do not fork a second clone algorithm. The owner is passed down only to object leaves. Array and UDT structure, ordering, panic rollback, partial acquisition cleanup, and release retry behavior must remain identical.

## Call-site migration inventory

The following are the first call-site families to audit and migrate:

1. `Environment.Declare`, `DeclareTyped`, assignment, array/UDT cell replacement, and teardown. The owner should represent the Environment that stores the value.
2. Procedure activation and retained ByRef parameter cells. The owner should represent the activation/Environment whose teardown releases the alias.
3. Class field and Static Environment storage. The owner should represent the actual owning Environment, not merely the declaring Context.
4. Context-owned return/LValue snapshots and pending clone cleanup. The owner should represent the cleanup queue that owns the clone.
5. Cross-project Class and Interface factory results. The consumer owner must be supplied before the temporary construction result escapes the caller operation lease.
6. Host adapter projections. Preserve existing Host lease forwarding; do not mislabel a borrowed Host object as an owned VBA Class reference.

Do not mass-replace every `CloneOwnedObjectReferences` call with an owner-aware call without first establishing the owning Environment/cleanup queue at that site. A wrong owner token is worse than the current explicit legacy behavior.

## Owner token lifecycle

A Context-wide token is not sufficient if an Environment can outlive the Context or be owned by a different cleanup queue. Prefer a token object attached to the actual owner whose close lifecycle is already explicit. The token should expose:

- stable identity for diagnostics and equality;
- admission state (open, closing, closed);
- retain/release accounting protected by one synchronization boundary;
- a snapshot of external owners for Context.Close diagnostics;
- deterministic completion only after all leases owned by that token have been released.

A Context must not wait for arbitrary external owners while holding lifecycle locks. Close should return a typed blocker and remain retryable; the caller can release the external reference and retry Close.

## Important unresolved policy detail

Before wiring owner tokens into every Environment, decide whether Environment ownership tokens aggregate to a declaring Context pin or whether the referenced Class lease directly pins the declaring Context. The former preserves nested Environment lifetime semantics but requires reliable dependency aggregation; the latter is simpler but can retain the whole project runtime longer than strictly necessary.

The initial safe implementation should pin the declaring Context for externally retained referenced Class objects. Narrower per-Environment detachment can be considered only after the Class instance's dependencies are enumerated.

## Regression gates

- Legacy object owners continue through `RetainObjectReference`.
- Owner-aware owners receive exactly the requested owner token.
- Nested array/UDT clone rolls back all acquired owner-aware leases on failure or panic.
- Rollback Release failure remains retryable and preserves the exact owner token.
- Environment A storing a referenced Class pins the declaring Context until A's last stored clone is released.
- A second Environment B can independently retain the same object; releasing A does not unpin B.
- A Context-internal clone does not get mislabeled as an external owner.
- Owner Close races with owner-aware clone admission and has one deterministic winner.
- Interface view clones preserve the underlying concrete Class owner's identity.
- Linux and Windows CI must expose actual job steps/logs before any pass is claimed.

## Validation

This is an API and call-graph design note. No runtime code was changed and no test pass is claimed.
