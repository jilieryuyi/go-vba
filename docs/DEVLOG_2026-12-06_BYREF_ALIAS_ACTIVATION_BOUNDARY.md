# ByRef alias activation boundary and Host lease contract

Date: 2026-12-06

## Findings

The source-level ByRef binder installs the caller's storage cell into the
callee frame with `Environment.BindReference`. The callee does not become the
owner of that cell: `Environment.Close` only releases cells whose
`ownerEnvironment` is the environment being closed.

For an indexed Host property l-value, the index snapshot is registered with
the Environment active when the proxy is created. Forwarding that proxy to a
nested procedure therefore must not transfer snapshot ownership to the callee.
The caller activation remains alive until the nested call returns.

## Changes

- Added a regression test that creates an indexed Host l-value in a caller
  activation, binds it as a ByRef alias in a callee activation, closes the
  callee, and verifies the proxy remains usable.
- The test then closes the caller activation and verifies that only then is
  the captured index snapshot released. The root Environment's independent
  object owner is released later by context teardown.
- Clarified the runtime contract for `ArgumentReferenceLease`: it protects a
  Host-owned ByRef location only through the public invocation's Read/execute/
  Write/rollback interval. Its release callback runs before the invocation
  returns, including error and panic paths. It is not a cross-call retention
  mechanism; adapters needing longer-lived storage must manage that lifetime
  independently.

## Architectural boundary

The runtime currently has no API that transfers a source-level ByRef cell to a
Host adapter for indefinite retention. The Host public-procedure API stages
caller-owned storage for one invocation, and the optional lease only protects
that invocation. This increment documents that boundary rather than adding an
unproven long-lived lease that could outlive a stack frame or deadlock across
nested callbacks.

## Verification

Not execution-verified. No successful Go, race, vet, or Windows Automation
result is available for this commit. GitHub Actions has recently failed before
runner allocation (`runner_id: 0`, zero steps).

Required:
- `gofmt -w internal/runtime/members.go internal/interpreter/host_member_ownership_test.go`
- `go test ./internal/interpreter -run 'ByRefAliasDoesNotReleaseCallerActivationLValue|IndexedHostLValue' -count=1`
- `go test ./...`
- `go test -race -count=1 ./...`
- `go vet ./...`
- Windows native Automation workflow

## Next

Audit all ByRef-capable l-value constructors for ownership registration,
including array element proxies, UDT field proxies, class members, and
registered external properties. Then add source-level nested-procedure tests
for forwarding each proxy category across multiple activation depths.
