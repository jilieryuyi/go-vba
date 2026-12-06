# ByRef proxy ownership audit and deeper indexed forwarding

Date: 2026-12-06

## Constructor audit

The l-value construction paths in `internal/interpreter/lvalue.go` fall into
three ownership groups:

1. **Cell-backed proxies** — array elements capture a base `*variable` and
   immutable numeric indices; UDT fields capture their parent cell and field
   name. These proxies write through the captured cell. They do not independently
   own the parent storage, and their validity is bounded by that storage's
   Environment/activation lifetime.
2. **Instance/module-backed proxies** — class member and module member access
   resolves through the owning instance/module storage. A ByRef alias borrows
   that storage; it does not transfer its owner to the callee frame.
3. **Host/external proxies** — direct Host members capture the receiver and
   dispatch interface; indexed Host and external indexed Property Get proxies
   additionally retain index argument snapshots. Those snapshots are registered
   with the active Environment, and are released when that owner closes.

The procedure binder's ByRef path binds aliases to the resolved caller cell.
`Environment.Close` releases only variables owned by that Environment, so
borrowed aliases in nested activations do not release caller-owned cells.

## Changes in this increment

- Extended `TestClassMethodByRefForwardsAliasedIndexedPropertyArguments`
  with a third procedure layer. The indexed Host-facing property l-value now
  passes through outer forwarding, inner forwarding, and the mutation method
  before the write-back is observed at the original receiver.
- No runtime ownership transfer was added: the current call binder and
  Environment model already express borrowed-cell semantics. Inventing a
  cross-activation retention lease for ordinary VBA ByRef would be incorrect
  without an explicit Host escape API and a defined owner-release protocol.

## Existing coverage identified

The repository already has focused tests for:
- standard-procedure alias forwarding and recursive/error unwind;
- indexed class properties passed ByRef and forwarded;
- multidimensional UDT-array nested-field aliases;
- duplicate aliases and mixed ByVal/ByRef paths;
- Host argument lease acquisition, stable ordering, panic, and release failures;
- activation-local indexed Host snapshot cleanup and retry.

These are source-level regression tests; they are not a substitute for running
the Go toolchain.

## Verification

Not execution-verified. GitHub Actions has been failing before runner allocation
(`runner_id: 0`, `steps: 0`). No Go, race, vet, or Windows Automation pass is
claimed.

Required when a runner is available:
- `gofmt -w internal/interpreter/class_byref_indexed_test.go`
- `go test ./internal/interpreter -run 'ClassMethodByRefForwardsAliasedIndexedPropertyArguments|ByRefAliasDoesNotReleaseCallerActivationLValue|IndexedHostLValue' -count=1`
- `go test ./...`
- `go test -race -count=1 ./...`
- `go vet ./...`
- Windows native Automation workflow

## Next

Review error/panic unwinding where a procedure frame is retained for cleanup
retry while a caller-owned proxy is still reachable. Then add explicit
multi-depth lifetime tests for UDT field and array-element proxies, and ensure
all cleanup retry registries preserve the original owner until release succeeds.
