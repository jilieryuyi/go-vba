# Persistent indexed l-value argument ownership

Date: 2026-12-06

## Problem

Indexed Host l-values copied their index slice but retained the original
Variant values. If an index was a COM-backed Object Variant, the proxy held a
borrowed wrapper with no explicit owner. The proxy could outlive the expression
that created it, and there was no deterministic point at which that retained
index graph was released.

Registered external indexed Property Get proxies had the same lifetime shape:
their evaluated index arguments were captured by closures and reused for
subsequent Get/Put/PutRef dispatches.

## Implementation

- Added `EvaluationContext.pendingLValueCleanup` as the ownership registry for
  persistent l-value argument snapshots.
- Added `retainLValueVariantSnapshots`, which clones each Variant's owned
  object-reference graph before the proxy captures it.
- `indexedMemberCell` now retains its index arguments through that helper.
- `registeredExternalPropertyCell` and `registeredExternalDefaultPropertyCell` now retain evaluated indexed Property Get arguments before capturing them in proxy closures.
- `EvaluationContext.Close` releases these snapshots deterministically before
  closing the Environment owners. Failed Release calls remain in the registry
  and are retried by a subsequent Close.

This is deliberately context-scoped ownership in this increment. It provides
an explicit, retryable disposal boundary without invalidating an l-value that
is still referenced by a ByRef activation. A later increment can narrow the
owner to a procedure/activation scope once every l-value escape path is
classified.

## Regression coverage

- Object-valued indexed Host arguments remain valid throughout proxy use.
- The caller's Environment object remains independently usable.
- Context teardown releases both the l-value snapshot and Environment owner.
- A transient Release failure leaves the exact l-value owner registered and a
  subsequent Close successfully retries it.

## Verification

Committed but not execution-verified. GitHub Actions jobs have continued to
fail before runner allocation (`runner_id: 0`, empty step arrays). No Go,
race, vet, or Windows Automation pass is claimed.

Required checks:

- `gofmt -w internal/interpreter/context.go internal/interpreter/host_member_ownership.go internal/interpreter/lvalue.go internal/interpreter/external_registry.go internal/interpreter/context_lifecycle.go internal/interpreter/host_member_ownership_test.go`
- `go test ./internal/interpreter -run 'IndexedHostLValue|ExternalPropertyPut|ExternalSetterBindingFailure' -count=1`
- `go test ./...`
- `go test -race -count=1 ./...`
- `go vet ./...`
- Windows native Automation workflow

## Next

Add the same ownership and retry guarantees for any other persistent
external-property proxy construction paths (including default properties),
then audit ByRef activation escape and disposal so procedure-local l-values
can be released at activation teardown instead of waiting for context Close.
