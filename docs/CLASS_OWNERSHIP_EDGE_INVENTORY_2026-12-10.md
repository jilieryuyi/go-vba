# Class ownership edge inventory — 2026-12-10

## Scope

This inventory follows the cross-project Class ownership handoff. It is based on the current `main` source and deliberately separates observed implementation behavior from proposed policy.

## Observed ownership edges

| Edge | Current mechanism | What it guarantees | What it does not guarantee |
|---|---|---|---|
| Context → Class instance | `registerClassInstance` / `unregisterClassInstance`, plus a cleanup dependency token | The declaring Context retains a retryable disposal obligation until instance cleanup succeeds | It does not distinguish external references from Context-internal values |
| Variant clone → Class instance | `classInstance.RetainObjectReference` via `runtime.ObjectReferenceOwner` | Each owned object-reference clone gets an independently releasable lease; final release can trigger disposal | The lease carries no owner-Context identity or ownership category |
| Interface projection → Class instance | `classInterfaceView.RetainObjectReference` delegates to the concrete instance | Interface views do not lose the concrete object's lease semantics | The projection does not pin the declaring Context independently |
| External Host interface projection → Host object | `externalInterfaceView` forwards modern owner leases or uses the legacy Automation clone/Close fallback | Wrapper projections preserve the wrapped Host object's existing ownership contract | It does not establish VBA Class runtime-state lifetime |
| Referenced Class construction → declaring Context | `NewReferencedClassInstance` and `NewReferencedClassInterface` hold caller and target operation leases during resolution/construction/projection | Context Close cannot tear down either Context in the middle of the construction operation | The operation leases end when the factory returns; they do not represent the returned object's lifetime |
| Cross-project procedure call → caller and target Contexts | `beginExternalOperation` and target-side invocation lease | Both Contexts remain admitted for the full call and result handoff | A returned object is not automatically tied to the caller's later lifetime |
| Class instance → owned fields / Static / event subscriptions | `classInstance.dispose`, `finishDisposeUnderGuard`, and retryable cleanup registries | Instance-owned resources are disposed through the existing ordered cleanup path | A live external projection does not currently veto declaring Context disposal |
| Context Close → registered Class instances | Context lifecycle snapshots the registry and calls `instance.dispose()` before closing dependent project/module environments | Failed disposal remains registered and blocks later dependent teardown | The disposal pass does not currently consult an external-owner category |

## Source-level evidence

- `internal/interpreter/context_lifecycle.go`: `registerClassInstance`, `unregisterClassInstance`, `snapshotClassInstances`; failed instances remain registered for Close retry.
- `internal/interpreter/context_lifecycle.go`: Context Close invokes `instance.dispose()` and returns `ErrClassInstanceCleanupPending` while any instance remains registered, retaining dependent Context resources.
- `internal/interpreter/class_runtime.go`: `classInstance.references` is incremented by `RetainObjectReference`; the corresponding lease decrements once and retries disposal after a failed final cleanup.
- `internal/interpreter/project_execution.go`: referenced Class factories hold operation leases during construction, but return the constructed Variant after those operation leases are released.
- `internal/interpreter/project_execution.go`: referenced Interface construction projects the created instance and returns the interface Variant; the projection's object-reference lease delegates to the concrete instance.
- `internal/interpreter/class_runtime.go`: class construction registers the instance with the declaring Context before field initialization and `Class_Initialize`.

## Critical distinction

The generic `references` counter cannot yet be interpreted as “external references”. It counts leases acquired through the runtime's generic owned-object-clone protocol. Those clones may be created by local Variant/Environment storage as well as by cross-project projections. Context-internal values and cross-project owners therefore cannot safely be distinguished by checking whether `references > 0`.

Likewise, the Context registry is not merely a weak lookup table: it owns the retryable disposal obligation and cleanup dependency token. Removing an instance from this registry early would risk losing `Class_Terminate`, field, Static, WithEvents, or Host cleanup work.

## Policy decision required before implementation

The intended externally visible behavior must be selected explicitly:

1. **Pin the declaring Context:** an external owner lease keeps the declaring runtime state alive; owner Close returns a typed retryable blocker until all external leases are released.
2. **Detach a self-contained object:** only viable if the instance can be made independent of its declaring Context, module/project registries, Static storage, Host callbacks, and runtime services. Current code does not establish this.
3. **Invalidate external leases on owner Close:** would make an object reference held by another project become unusable and requires a typed invalidation protocol. This is not equivalent to normal VBA object-reference behavior.

The current code supports none of these policies as a complete cross-project lifetime contract. Do not implement a partial counter or alter Context.Close ordering until the policy and lease propagation boundary are agreed.

## Safe next implementation boundary

The next code change should be an explicit *owner-aware lease capability*, separate from generic Variant clone retention. It must identify the consuming Context (or another stable owner identity), be propagated through Variant/Interface projection cloning, and be released only when that owner has dropped its last reference. The declaring Context's Close path can then report external owners without confusing them with its own internal clones.

Before adding the capability, trace the generic runtime clone call graph and identify every place where an object reference crosses an Environment/Context ownership boundary. A new method on `classInstance` alone is insufficient: if runtime clones continue calling only the unqualified `RetainObjectReference`, the new external-owner count will silently miss real references.

## Required regression matrix

- Owner Context Close with no external owner and many internal Variant clones: internal cleanup completes.
- Consumer Context retains a referenced Class, then owner Close: typed blocker is reported and all owner runtime state remains usable.
- Consumer drops the last reference: owner Close succeeds and runs `Class_Terminate` exactly once.
- Two consumer Contexts retain the same object: closing one consumer does not release the other consumer's ownership.
- Interface projection and concrete object Variant share the same external owner identity.
- Clone failure partway through a batch rolls back all owner-aware leases without leaking a count.
- Cleanup error/panic keeps the exact external lease retryable.
- Owner Close racing retain/release has one linearized outcome and never disposes a still-owned instance.
- Context-internal reference cycles still unwind through the existing cleanup dependency protocol.

## Validation status

This is a source inventory and design boundary, not a code implementation or test pass. The latest observed push workflow associated with commit `9c75911` reported failed Linux and Windows jobs with missing steps/logs. Re-run validation against the implementation commit once the workflow provides actionable job output.
