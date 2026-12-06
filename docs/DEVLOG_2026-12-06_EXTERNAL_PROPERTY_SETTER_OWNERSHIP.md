# External Property Put / PutRef setter value ownership

Date: 2026-12-06

## Problem

The external setter slot builder accepted a trailing RHS Variant and treated it
as an owned temporary. In one caller, the RHS can be a borrowed read from a VBA
Environment variable. Releasing that value as if it were a temporary could
consume the Environment's COM wrapper while the variable still refers to it.

This is a lifetime bug at the interpreter/Automation boundary, not a change to
VBA's object identity semantics.

## Implementation

- `assignRegisteredExternalSlots` now clones the RHS object-reference graph
  before transferring it to the trailing-argument binder.
- `evaluateExternalArgumentSlotsWithTrailing` now documents and enforces
  ownership of trailing Variant values: it snapshots them into dispatch slots,
  releases the transferred input owner exactly once, and keeps cleanup
  responsibility if signature binding fails before the ordinary slot cleanup
  is installed.
- Slot cleanup and transferred-input cleanup are kept separate to avoid
  double-releasing the same wrapper when a later argument validation fails.
- The dispatch slot continues to own its independent snapshot; the ordinary
  Host dispatch boundary releases that snapshot after invocation.

- Follow-up hardening tracks whether the original trailing RHS is still owned by the initial bound slot or has been detached into its own cleanup owner. This ensures early BindArguments failures release the transferred RHS, later validation failures release both the slot clone and detached original without double-releasing either. Commits: `978b16c8`, `433865a6`.

## Regression coverage

Added tests in
`internal/interpreter/host_member_ownership_test.go`:

- Property Put and Property PutRef both receive a valid object reference while
  the caller's borrowed Environment value remains usable.
- Temporary setter snapshots are released after dispatch, while the
  Environment's own reference is released only when the EvaluationContext is
  closed.
- An indexed setter signature-binding failure releases its private RHS
  snapshot, does not dispatch, and does not consume the caller's Environment
  reference.

## Verification

The code and tests are committed but not execution-verified. Recent GitHub
Actions jobs for this repository are failing before runner allocation
(`runner_id: 0`, empty step arrays). No Go test pass, race pass, vet pass, or
Windows Automation pass is claimed.

Required verification when a runner is available:

- `gofmt -w internal/interpreter/external_registry.go internal/interpreter/host_member_ownership_test.go`
- `go test ./internal/interpreter -run 'ExternalPropertyPut|ExternalSetterBindingFailure' -count=1`
- `go test ./...`
- `go test -race -count=1 ./...`
- `go vet ./...`
- Windows native Automation workflow

## Next

Continue the same audit for non-Type-Library Host `LetMemberWithArguments`
and `SetMemberWithArguments` paths. Then make persistent indexed Property Get
l-value argument snapshots deterministically disposable at their owning
scope/l-value lifetime rather than relying only on per-dispatch clones.
