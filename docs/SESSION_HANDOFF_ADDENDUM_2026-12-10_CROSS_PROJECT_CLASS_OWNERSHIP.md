# Cross-project Class object ownership boundary — 2026-12-10

## Purpose

Define the next lifecycle workstream after the 2026-12-10 Context admission and external object-reference lease hardening. This note records the unresolved ownership boundary; it does not claim that Class instances can already outlive their declaring EvaluationContext.

## Current implementation facts

- `classInterfaceView` forwards `runtime.ObjectReferenceOwner` retention to its concrete `classInstance`.
- `externalInterfaceView` forwards the modern Host ownership lease and preserves the legacy Automation clone/close fallback.
- Referenced Class and interface construction retain caller and declaring-project Context operation leases through construction, initialization, contract lookup, and projection.
- Cross-project procedure invocation retains caller and target operation leases for the duration of the call.
- `EvaluationContext.Close` still owns a registry of Class instances and attempts their disposal during Context teardown.
- The generic Class reference count is also affected by ordinary owned Variant clones. It is therefore not a reliable discriminator between Context-internal references and independently retained external references.
- The current ownership forwarding closes lease-loss gaps at wrapper boundaries; it does not make an object independently executable after its owner Context closes.

## Design constraint

Do not change Context shutdown by merely checking whether the generic reference count is non-zero. Internal Environment values, temporary Variant clones, and external cross-project references have different ownership meanings. Treating them as one count can either leak Context-owned instances or dispose objects still held by another project.

The next implementation must make the ownership category explicit while preserving these invariants:

1. Context teardown must release all Context-internal ownership without requiring callers to manually clear every local variable.
2. A retained external reference must have a deterministic, idempotent release path.
3. A failed or panicking release must remain represented as a retryable cleanup obligation; ownership must not be silently discarded.
4. Wrapper/interface projections must retain and release the underlying concrete instance exactly once per lease.
5. No new object operation may enter after the relevant owner Context has crossed its teardown admission boundary.
6. Reentrant `Class_Terminate` and Host Release callbacks must not deadlock teardown or create untracked ownership.
7. The semantics of using an externally retained object after its declaring Context closes must be explicit. A lease alone does not guarantee that the object's Environment, procedures, or runtime services remain usable.

## Implementation sequence

### O1 — Inventory ownership edges

- Enumerate every Class-instance retain/release path.
- Classify each edge as Context-owned, Environment-owned, invocation-scoped, Variant-clone-owned, or externally retained.
- Identify whether any existing edge is represented only by the generic reference counter.
- Record the teardown dependency of each edge and its release callback.

### O2 — Define the external-owner contract

- Introduce a distinct ownership token or owner registry for external references; do not overload the generic Variant clone count.
- Specify whether an external lease pins only the instance allocation or also the minimum declaring-Context execution state.
- Define behavior for owner Context Close while external leases remain: reject/defer Close, detach a self-contained object, or invalidate the external lease with a typed error. Select one policy based on runtime invariants before implementation.
- Preserve compatibility for Hosts that expose only borrowed references or the legacy clone contract.

### O3 — Implement lifecycle transitions

- Make retain admission and Context teardown linearizable.
- Ensure final external release and Context Close cannot both dispose the same instance.
- Preserve pending release obligations across returned errors and panics.
- Keep callback execution outside locks where required for reentrancy.
- Keep the existing explicit-release behavior and avoid introducing implicit COM reference-counting claims.

### O4 — Regression matrix

Add deterministic tests for:

- Internal Variant clone does not masquerade as an external owner.
- Multiple external leases release independently and dispose only after the selected ownership policy permits it.
- Interface projections share the concrete instance's ownership.
- Cross-project reference release after caller Context teardown.
- Owner Context Close racing external retain and release.
- Release error followed by successful retry.
- Release panic followed by successful retry.
- Reentrant `Class_Terminate` that creates or releases another object.
- No duplicate `Class_Terminate`, Host Release, or disposal callback.
- Race-detector coverage for the ownership registry and admission transitions.

## Validation requirements

- Run focused lifecycle tests repeatedly.
- Run `go test ./...`, `go test -race ./...`, and `go vet ./...` on Go 1.23.
- Verify the repository-wide `gofmt -l .` gate.
- Verify both Linux and Windows native Automation workflows with actual job steps and logs.
- Do not report a test as passed based only on a workflow status or a job with missing steps/logs.

## Non-goals

- Do not duplicate the existing Go Office document kernel.
- Do not add Office-specific behavior to the language runtime.
- Do not claim general concurrent execution safety for one shared `EvaluationContext`.
- Do not silently redefine borrowed Host references as owned references.
- Do not infer independent post-Close execution from the existence of an object-reference lease.

## Exit criteria

This workstream is complete only when the ownership policy is documented, every ownership edge has an explicit category, teardown/release races have deterministic regression coverage, failed cleanup remains retryable, and the required Go/Linux/Windows validation has usable evidence.
