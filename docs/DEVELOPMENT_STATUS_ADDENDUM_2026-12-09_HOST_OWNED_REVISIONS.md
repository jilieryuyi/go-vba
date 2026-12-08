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

## Limits

This initial contract covers simple Host member properties. Indexed/default member providers need an argument-aware storage identity/revision contract; they are not covered by this member-name-only interface. Host adapters must opt in explicitly. Existing adapters remain source-compatible.

No local Go test, race-detector, or Windows Automation execution is available in this session. CI must be inspected before claiming verification.
