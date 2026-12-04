# Type Library Runtime Binding

## Status

Design and implementation contract for the next Type Library work package. This document does not claim that external Automation members can already be invoked. The current implementation loads platform-neutral Type Library metadata and exposes it to semantic scope resolution; AST member binding and runtime dispatch remain separate work.

## Objective

Complete the path from a VBA reference to a callable external Automation member without coupling the language core to Windows OLE, the registry, Excel, Word, or the existing Go Office kernel.

The intended pipeline is:
1. A project reference identifies a loaded project or Type Library.
2. Semantic resolution selects a type/member using VBA case-insensitive lookup and the established reference precedence.
3. Binding records the external library identity, type identity, member identity, invocation kind, parameter metadata, and source location.
4. Runtime evaluates the receiver and arguments using normal VBA Variant/coercion/ByRef rules.
5. A host-provided Automation adapter performs the external invocation.
6. The result or host error is converted back into a VBA value/runtime error.

No stage should silently turn an unresolved external member into an arbitrary host call.

## Architectural boundaries

### Language core

The core owns type/member name resolution and ambiguity diagnostics; binding metadata independent of a specific operating system; VBA argument evaluation order, named-argument mapping, Optional/Missing behavior, ByVal/ByRef rules, and Property Get/Let/Set selection; conversion between runtime values and the adapter's neutral argument/result representation; and mapping adapter errors into structured VBA RuntimeError values.

The core must not import Windows COM packages, inspect the registry, activate COM classes, or depend on Office document model types.

### Host adapter

The adapter owns locating or activating an external object subject to explicit host policy; mapping a neutral type/member identity to a concrete Automation dispatch target; calling methods and properties using the host's invocation mechanism; mapping object references and interface views while preserving identity; and translating host errors and supporting reference-aware arguments where the host can safely do so.

A platform without Automation support may provide no Type Library provider or an adapter that rejects invocation with a stable capability error. Parsing and semantic analysis must still work.

## Binding model

A bound external member must retain, at minimum:
- Library identity: GUID, major/minor version, LCID, and resolved library name.
- Declaring type identity and kind.
- Member name and stable member identifier (DISPID when available).
- Invocation kind: method, Property Get, Property Let, or Property Set.
- Return type metadata.
- Ordered parameter metadata: name, type, Optional, default value, ByReference, and direction.
- Default-member metadata.
- Source span of the receiver/member expression.

Do not bind by member name alone after semantic resolution. Names can repeat across interfaces and libraries. The declaring type and library identity are part of the binding key.

## Resolution and dispatch rules

1. Preserve the existing lookup order documented by semantic scope implementation. Local/module/project declarations must not be displaced by a Type Library symbol.
2. Apply VBA case-insensitive identifier comparison.
3. Report ambiguity when the active reference policy cannot select one external declaration. Do not rely on Go map iteration order.
4. Keep method and property invocation kinds distinct. A Property Get is not a method merely because both are represented by callable metadata.
5. Resolve default members only when the language operation requires implicit default-member dispatch. Explicit member syntax must remain explicit.
6. Validate named arguments against the selected member's parameter names before entering the adapter.
7. Preserve Optional/Missing and ByRef direction metadata through the adapter boundary. An [in] parameter must not be written back as though it were [out] or [in,out].
8. Do not infer a successful host call from metadata alone. Missing adapter capability, activation failure, and invocation failure are runtime errors with preserved causes.

## Suggested adapter contract

The adapter contract should accept a resolved external member descriptor and evaluated arguments, rather than raw source text or an unqualified member name. It should return a runtime-neutral value plus any reference write-backs. The contract should also expose an object identity token so repeated wrappers around the same host object preserve VBA Is semantics.

The adapter must declare its capabilities explicitly. Support for indexed properties, default members, ByRef write-back, event sources, and object activation must be independently discoverable. Unsupported operations should fail deterministically.

The concrete public Go API should be added only after the internal descriptor and invocation semantics are covered by tests; avoid exposing unstable internal AST or semantic types.

## Incremental implementation sequence

### TLIB-03 — External member binding
- Add a bound-member representation to semantic analysis.
- Bind qualified member expressions against the resolved external type.
- Preserve member identity and invocation kind.
- Add diagnostics for unknown members, ambiguous members, and invalid invocation kinds.
- Test case-insensitive lookup, reference ordering, shadowing, overload/signature distinctions, and source locations.

### TLIB-04 — Runtime Automation dispatch
- Add a narrow runtime capability interface for external member invocation.
- Implement method invocation and Property Get first.
- Then implement Property Let/Set and indexed properties.
- Reuse the interpreter's existing argument binder and Variant conversion rules.
- Test with an in-memory fake adapter; no Windows or Office dependency.

### TLIB-05 — ByRef, defaults, and object identity
- Add reference-aware arguments with explicit direction.
- Ensure write-back is transactional from the interpreter's perspective where possible; document that rollback cannot guarantee an external host transaction.
- Add explicit and implicit default-member tests.
- Verify repeated host wrappers preserve object identity.

### TLIB-06 — Activation and real providers
- Define capability-gated object activation.
- Add platform-specific providers/adapters outside the language core.
- Keep in-memory fixtures as the portable baseline.
- Add optional Windows integration tests only after the fake-adapter contract is stable.

## Acceptance matrix

| Area | Required evidence |
|---|---|
| Name resolution | Case-insensitive, local shadowing, reference order, ambiguity |
| Binding | Stable library/type/member identity and source span |
| Invocation kind | Method/Get/Let/Set are not conflated |
| Arguments | Positional, named, Optional/Missing, invalid names/count |
| ByRef | Direction-aware write-back and failure behavior |
| Values | Scalar, Null/Empty, arrays, object identity, return conversion |
| Errors | Host cause preserved and mapped to structured VBA errors |
| Capability | Unsupported adapter operations fail deterministically |
| Portability | Core tests pass without Windows, Office, or COM |

## Non-goals

This work does not implement Excel/Word object models, reproduce Office's object libraries, or duplicate the existing Go Office document engine. Those remain host responsibilities behind the adapter boundary.
