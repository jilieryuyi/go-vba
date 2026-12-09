# Development addendum — Class field access invocation leases

Date: 2026-12-09

## Problem

Class procedure calls already acquired an invocation lease, and disposal refused to proceed while any invocation lease remained active. Direct host access to ordinary class fields and indexed array fields did not consistently participate in that lifecycle protocol. A host could pass the initial alive check and then race with teardown of the instance Fields Environment.

## Change

The following field-access paths now acquire an invocation lease for the complete operation:

- Direct field reads through `ReadMember`.
- Direct scalar assignments through `LetMember` and `SetMember`.
- Indexed array reads through `readArrayField`.
- Indexed array writes through `writeArrayField`.

These paths use the ordinary invocation lease entry point. They therefore reject host member access once disposal admission has started, even if the caller context currently points at the instance during Class_Terminate. The termination callback itself continues to access instance fields through its bound VBA execution Environment; it does not need a host-accessor exception. The Fields pointer is snapshotted under the Static/Fields registry mutex for direct scalar access. Array cell operations retain their already-acquired outer lease when resolving the cell, avoiding a second lifecycle check that could spuriously reject an operation while a concurrent disposal attempt backs out after observing that lease.

Property Get/Let/Set procedure calls continue to use their existing procedure invocation and Host ByRef transaction leases; this change does not add a second ownership model to procedure execution.

## Lifecycle invariant

A field operation and disposal now have a single admission ordering:

1. If the field operation acquires its invocation lease first, disposal observes an active invocation and returns the existing retryable in-progress error.
2. If disposal marks the instance as disposing first, the field operation is rejected with `ErrObjectDisposed`.
3. Class_Terminate can still access its own fields through the active bound-procedure execution frame; external host accessors do not inherit that privilege.

## Validation status

The change is committed, but the repository's Actions jobs continue to terminate before provisioning a runner (empty step lists, no runner name). No local Go toolchain is available in this execution environment. Run `gofmt`, `go test ./...`, and `go test -race ./...` on a functioning runner before treating this change as verified.

## Next

Audit any remaining public member accessors and host adapter paths that touch instance Fields outside a procedure invocation. Then add deterministic tests around field-access admission and disposal retry semantics.


## Follow-up — centralized leased scope snapshots

The direct scalar field paths and indexed-array cell resolver now share
`fieldsEnvironment()`. The helper snapshots the instance Fields Environment
under `staticLocalsMu` and returns `ErrObjectDisposed` when the scope has
already been detached. Its contract is intentionally narrow: callers must
already hold an invocation lease. That lease, rather than the pointer snapshot
mutex, keeps the Environment alive for the full member operation.

This removes four independently maintained pointer-snapshot sequences and
makes the lifecycle precondition explicit at the helper boundary.

Commit: `2d2b6e9050e477e1b206f835fd0926ba9a12e749`.

## Validation status — follow-up

The push workflow completed with failure. Both jobs (`Test (Go 1.23)` and
`Windows native Automation (Go 1.23)`) report failure with no step details
provided by the workflow API. This does not establish a compile or test
failure, but it also does not verify the change. Run `gofmt`,
`go test ./...`, and `go test -race ./...` on a functioning runner.

## Next implementation batch

Continue the accessor audit beyond direct fields and array cells:

- Verify every public host entry point that resolves an instance member either
  acquires its own invocation lease or delegates to a procedure path that does.
- Add deterministic race tests for disposal admission against host Property Get,
  Property Let/Set, named-argument dispatch, and default-member dispatch.
- Review whether the Fields Environment needs a dedicated synchronized cell
  lookup API instead of direct access to its declaration map from the array
  resolver; preserve the single-admission lease invariant while doing so.


## Follow-up — Optional argument binding admission

A second lifecycle window was found during the host-entry audit. Class
procedure Optional defaults are evaluated in a temporary class execution frame
before `invokeBound` obtains the procedure's normal invocation lease. The
binding helper previously switched `EvaluationContext.Variables` directly to
the instance Fields Environment during this preparation phase. Disposal could
therefore close that Environment while an Optional default expression was
being evaluated.

`bindOptionalClassProcedureArgument` now obtains its own short-lived
invocation lease before snapshotting Fields through `fieldsEnvironment()`.
The lease remains held through Optional default binding and is released on
every return path. The subsequent procedure execution still obtains its
ordinary independent lease; no lease is transferred or double-released.

A regression test, `TestOptionalClassArgumentBindingRejectsDisposalAdmission`,
models disposal winning admission and verifies that Optional binding returns
`ErrObjectDisposed` before it switches the caller frame.

Commits:

- `d095b1cc13d8f8c460a4785a5bece0be8538f32a` — lease class scope during Optional binding.
- `68853b321ba4dbb4e6273fc557664efdc850af06` — add regression test.
- `807337f6114a50339c56732eff9029dbcea6827e` — keep test assertions limited to comparable state.

Validation: the workflow lookup for the latest test commit returned no run.
No passing CI result is available yet; run `gofmt`, `go test ./...`, and
`go test -race ./...` on a functioning Go runner.


## Follow-up — scoped Environment cell lookup

The indexed class-array resolver no longer reads `Environment.values`
directly. A new internal `Environment.localCell` lookup expresses the required
semantics explicitly: resolve only a cell in the current scope, reject an
expired scope, and never fall through to a lexical parent. The caller must
hold the Environment lifetime lease while retaining the returned cell pointer;
class array read/write paths satisfy this through their invocation lease.

`arrayFieldCell` now uses this helper and preserves the class-field-specific
unknown-variable error. A regression test verifies local-only lookup,
non-inheritance, and rejection after Environment closure.

Commits:

- `a0506d54cce3166582ce4f1e0561de9c3651c3b8` — add scoped local-cell lookup.
- `103bfe44d2998e577bf10ea33be685e6c8a42b95` — route class array access through it.
- `1e2318bc54b9b4eca6135eda1dff9f047bbae824` — add lookup semantics test.
- `ca1c6c1564706a52238a520abba379e03c3ef94f` — use the runtime Long constructor in the test.

Validation remains pending. The previous Actions rerun was queued, and no
successful Go or Race test result has been observed. Continue to require
`gofmt`, `go test ./...`, and `go test -race ./...` before marking this
batch verified.


## Follow-up — Property Let/Set binding admission

The host-facing Property Let/Set preparation path had a lifecycle gap:
`invokePropertySetter` bound supplied arguments before delegating to
`invokeBound`. Binding can read caller-owned ByRef references and evaluate
Optional index defaults, so protecting only the eventual procedure body did
not cover the complete host call transaction.

`invokePropertySetter` now acquires an outer invocation lease before signature
validation and argument preparation, and retains it through `invokeBound`
and its temporary argument-cell cleanup. The procedure body still takes its
own nested execution lease. This mirrors the outer transaction lease already
used by named Host procedure dispatch.

A regression test,
`TestPropertySetterBindingRejectsDisposalAdmission`, verifies that disposal
winning admission is rejected before setter argument preparation begins.

Commits:

- `634f32cdc76dc9c16187540c19039c9f25e69656` — protect Property Let/Set binding.
- `c3cba2c8d5b4595866608cca70b74401a135ffc7` — add disposal-admission regression test.

Validation is pending. No local Go toolchain is available here; require
`gofmt`, `go test ./...`, and `go test -race ./...` on a functioning runner.


## Follow-up — source-level setter and member-call transactions

The source-level indexed Property Let/Set path and ordinary class member-call
path also prepared arguments before the procedure body's lease was acquired.
In particular, indexed assignment evaluates AST argument expressions and binds
ByRef storage before entering the setter. A receiver could otherwise begin
disposal between member resolution and that preparation work.

The following entry points now acquire an outer invocation lease:

- `assignPropertyWithArguments`: covers AST index evaluation, ByRef binding,
  and the eventual setter/array write.
- `invokeCall`: covers source-level argument evaluation, Optional binding,
  and dispatch before the nested `invokeBound` execution lease.
- `invokePropertyGetDefault`: keeps the owning object alive across the
  zero-argument Property Get and delegated default-member invocation.

The nested leases are intentional: each lower-level operation remains safe
when called independently, while the outer lease makes the full higher-level
transaction indivisible with respect to disposal admission.

Regression test:
`TestClassMemberBindingRejectsDisposalAdmission` verifies that source member
binding entry points reject a receiver when disposal has already won admission.

Commits:

- `54607ba16ae0424a3ec94b510d70e5298cfd1247` — lease member binding and default dispatch.
- `bdd8cfe825518606ebb37140046146ab6b7bba4e` — add disposal-admission regression test.

Validation remains pending; run `gofmt`, `go test ./...`, and
`go test -race ./...` on a functioning Go runner.


## Follow-up — Host positional argument binding

The host positional call helper `invoke` still prepared arguments before
`invokeBound` acquired the procedure-body lease. Unlike
`invokeNamedProcedure`, this path did not have an outer transaction lease.
Optional default expressions and temporary ByRef cells therefore needed the
same protection already applied to named Host calls.

`invoke` now acquires an outer invocation lease before
`bindHostMemberArguments` and retains it through nested procedure execution
and temporary argument-cell cleanup.

The existing disposal-admission regression test now also exercises this
Host positional path.

Commits:

- `9f0e6fe963221e003b6dc0f7c16d73e3e1dbd621` — lease Host positional binding.
- `dd6283fcdf23e99b2485eeb0cca2cbb8ffdb71d0` — extend admission regression coverage.

Validation remains pending; no successful Go or Race workflow has been observed.


## Follow-up — Public Host member-operation admission

A second pass over the public Host-facing member APIs found that several methods
performed `ensureAlive`, member lookup, and access checks before delegating to
a helper that acquired its own lease. The helper protected execution, but the
public operation was not admitted atomically at its boundary.

Added an outer invocation lease to:

- `ReadMemberWithNamedArguments`
- `InvokeMember`
- `LetMember` and `SetMember`
- `LetMemberWithNamedArguments` and `SetMemberWithNamedArguments`

Nested dispatch continues to use its existing leases. This intentionally
keeps the public operation admitted across lookup, access validation, dispatch,
and field access without transferring or double-releasing the nested lease.

Extended `TestClassMemberBindingRejectsDisposalAdmission` to assert that all
six public APIs reject admission with `ErrObjectDisposed` once disposal has
started.

Commits:

- `0c98ebdb80b6439e7d043760fc8156a120385297` — lease public Host member operations.
- `fc4d471af5516451811c184c3c627c3326f2448d` — cover public admission rejection.

CI diagnostics for the preceding run were unavailable: GitHub's job-log
download returned a missing-blob response and the step endpoint returned no
steps. Validation for this follow-up remains pending.


## Follow-up — Remaining public Host APIs and ByRef write-back admission

A broader inventory of the exported class-instance Host surface found additional
operations whose lookup or argument preparation preceded the lease already
acquired by a nested helper. Added an outer invocation lease to:

- `InvokeMemberWithNamedArguments`
- `AssignPropertyWithNamedArguments`
- `DefaultMemberName`
- `InvokeDefaultMemberWithNamedArguments`
- `AssignDefaultPropertyWithNamedArguments`
- `InvokeMemberWithWriteBack`

This covers the complete public operation, including named argument lookup,
default-member resolution, Host parameter binding, procedure execution, and
ByRef snapshot publication. Existing nested leases remain independent and are
not transferred.

Extended `TestClassMemberBindingRejectsDisposalAdmission` with disposal
admission assertions for all six APIs.

The CI workflow at `.github/workflows/ci.yml` already uploads Linux and
Windows diagnostic artifacts on every run (test output, vet output, formatting
output, and coverage where applicable). The earlier failed run's logs could
not be retrieved through the available job-log endpoint; the diagnostic
artifact from a new run should provide actionable failure output.

Commits:

- `66774627775082a8f4f58d732211e4f4af28d617` — lease remaining public Host APIs.
- `35491ab3e84b1c306cbdb4e7c0d63c560612ed20` — test their disposal admission.


## Follow-up — Bare public member reads

The exported `ReadMember` entry point still performed liveness checks,
Property Get lookup, and access validation before acquiring a lease on its
field-read branch. Added an outer invocation lease at the public boundary.
The existing field-read and Property Get dispatch leases remain nested and
independent.

Extended `TestClassMemberBindingRejectsDisposalAdmission` to verify that a
bare `ReadMember` call is rejected with `ErrObjectDisposed` after disposal
admission closes.

Commits:

- `f96ed0d3d40d02c91143b40f0401f909b3976e96` — lease public member reads.
- `01f195380fe14d33638885079975127e25a5f44a` — cover read admission rejection.
