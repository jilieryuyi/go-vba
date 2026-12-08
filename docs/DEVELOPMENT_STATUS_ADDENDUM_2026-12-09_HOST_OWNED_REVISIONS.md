# Development status addendum — Host-owned member revisions

Date: 2026-12-09

## Host revision contract

Added `runtime.HostMemberRevisionProvider`:

```go
type HostMemberRevisionProvider interface {
    HostMemberRevision(memberName string) (uint64, error)
}
```

A Host object may implement this optional capability to expose the authoritative revision of a member storage location. The interpreter uses it for Host member proxy version reads and Automation ByRef snapshots instead of relying solely on its context-local counter.

Contract requirements for adapters:
- Revisions are monotonically increasing for the lifetime of the Host object identity; wraparound and reset are unsupported.
- Every mutation advances the relevant member revision, including mutations originating outside GoVBA.
- Revision reads are concurrency-safe and do not mutate Host state.
- The revision is scoped to the member name using VBA's case-insensitive member semantics.

If the provider is absent, GoVBA retains its existing context-scoped proxy revision behavior.

## Regression coverage

The test Host object now implements the provider. A regression test mutates a property directly through the Host setter, bypassing `variable.assignValue`, and verifies that the proxy observes the increment. It then writes through the interpreter and verifies the same Host-owned counter advances again.

The Automation reference snapshot/version and write-lease version paths use the Host-owned revision through the variable's unified revision reader.

## Argument-aware member locations

Added the optional `runtime.HostMemberLocationRevisionProvider` contract:

```go
type HostMemberLocationRevisionProvider interface {
    HostMemberLocationRevision(memberName string, arguments []NamedArgument) (uint64, error)
}
```

The interpreter binds detached, evaluated argument snapshots to indexed and default-member proxy cells. Named argument names are preserved, so distinct indexed locations can expose independent versions. This provider takes precedence over the simpler member-name-only provider. Existing adapters remain source-compatible.

The new regression test verifies that two named indexed locations return distinct revisions and that mutating the caller argument slice after proxy creation does not alter the captured location.

## Limits

The provider is an opt-in contract. Host implementations must synchronize their revision reads with Host mutations; GoVBA cannot make an unsynchronized Host object safe. The ordinary Host member proxy now uses the same binding helper as indexed/default/external proxies, preferring the argument-aware provider and falling back to the legacy member-only provider only for scalar locations. The test Host adapter uses an RWMutex, and a concurrent mutation/revision-read regression test checks monotonicity and the final revision. Registered Type Library property proxies now pass their evaluated index arguments through the same contract. Further work remains for nested host proxy chains and for adapter-level tests that exercise real Automation write-back under concurrent Host mutation.

No local Go test, race-detector, or Windows Automation execution is available in this session. CI must be inspected before claiming verification.


### Atomic Host value/revision snapshots

Added the optional `runtime.HostMemberLocationSnapshotProvider` contract. A Host adapter can now return a property value and its revision under one Host-side lock. When present, Automation's `ReadDispatchReferenceSnapshot` uses this atomic pair instead of performing a separate property read followed by a revision read. This closes the race in which an out-of-band Host mutation could occur between those two reads. Existing adapters remain compatible and continue using the prior read/revision fallback; adapters requiring strict snapshot consistency should implement the new interface and synchronize it with all mutation paths.
