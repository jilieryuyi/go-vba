# Windows COM IDispatch event sink

Date: 2026-12-07

## Implemented

Files:
- `internal/runtime/automation_event_sink_windows.go`
- `internal/runtime/automation_event_sink_windows_test.go`
- `internal/runtime/automation_connection_point_windows.go`

The native event sink exposes the seven-slot IDispatch vtable (IUnknown plus GetTypeInfoCount, GetTypeInfo, GetIDsOfNames, and Invoke). Vtable and object storage are allocated with VirtualAlloc rather than exposing a Go heap object to COM. A process-local registry maps the native interface address to the Go handler. QueryInterface supports IID_IUnknown and IID_IDispatch; AddRef/Release manage the native object's lifetime.

Invoke validates IID_NULL, captures DISPID/LCID/flags, snapshots scalar VARIANTARG values and counted BSTR payloads, and reverses rgvarg into formal argument order. The callback receives an owned Go copy for ordinary values and callback-scoped borrowed references for supported VT_BYREF values. Handler errors and panics are contained and returned as E_FAIL. Unsupported payloads are rejected rather than exposing untracked native pointers.

Added STA/MTA `AdviseEventSink` convenience methods to connect the sink to an existing connection point. The sink can advertise the source's custom outgoing dispinterface IID, and Advise validates that the sink and connection point agree on that IID.

## Argument adaptation and ownership

`NativeAutomationEventCall.AutomationArguments` maps native named arguments by DISPID and positional arguments into formal parameter order. Typelib-derived metadata supplies names, direction, optionality, declared type, and defaults. Omitted optional parameters preserve Missing unless metadata supplies a default.

A ByRef argument's `Value` can contain an object snapshot whose lifetime is borrowed from the native Invoke callback. The adapter must pass that Variant through without calling `Variant.Clone`: Clone deliberately drops object leases and ownership metadata, so cloning a borrowed interface snapshot would detach it from the scope that owns its temporary COM reference. Non-ByRef values are cloned before being handed to the interpreter, preserving the ordinary value-isolation contract. This distinction was corrected in commit `8af2d817730733e8f502be102694d709a89a5567`.

## Tests

- QueryInterface identity and reference-count lifetime.
- Invoke metadata and reversed scalar/BSTR argument order.
- BSTR payload copied before the native call returns.
- Unsupported object arguments rejected when they are not represented through a supported ByRef path.
- Handler error and panic translated to HRESULT.
- Named DISPID mapping alongside positional slots, including native DISPPARAMS ordering.
- Omitted Optional parameters, Missing propagation, and typelib-provided defaults.
- Callback-scoped ByRef read/write and expiry for scalar, BSTR, VARIANT, SAFEARRAY(VARIANT), IDispatch, and IUnknown paths.
- Interface AddRef/Release balance and preservation of borrowed object snapshots during argument adaptation.

A focused regression now verifies that adapting an object-bearing ByRef event argument preserves the borrowed wrapper without cloning it, while ordinary by-value object arguments still receive an independent clone.

## Deliberate limitations

- GetTypeInfo remains E_NOTIMPL and GetTypeInfoCount reports zero. GetIDsOfNames now supports an optional caller-supplied, case-insensitive name-to-DISPID table; it is not a substitute for a real ITypeInfo/type library implementation.
- Event handlers execute synchronously on the COM caller's thread. The caller must keep work bounded and must not hold unrelated Go locks across COM calls. VBA runtime dispatch/reentrancy policy still needs an explicit bridge.
- EXCEPINFO description/scode population for handler errors and panics is implemented. `puArgErr` now reports the offending native `rgvarg` slot for argument-conversion failures. Event-interface type information and complete typelib-driven WithEvents integration remain pending.
- Native ByRef support is limited to the explicitly decoded and ownership-tracked base VARTYPEs in the Windows implementation; unsupported bases fail rather than silently coercing.

## Validation

No Windows/amd64 execution environment was available during this documentation update. Recent Actions jobs have repeatedly failed before runner allocation or without actionable step logs. Do not claim gofmt, compilation, focused tests, full tests, race, vet, or Windows Automation passed until an actual runner executes the commands.

Run:

```sh
gofmt -w internal/runtime/automation_event_sink_windows.go internal/runtime/automation_event_sink_windows_test.go internal/runtime/automation_connection_point_windows.go
go test ./internal/runtime -run 'TestNativeAutomation(EventSink|ConnectionPoint|EventSubscription)' -count=1
go test ./...
go test -race ./internal/runtime
go vet ./...
```

## 2026-12-07 continuation — malformed DISPPARAMS storage

- Source review found that `Invoke` bounded `cArgs` and checked `cNamedArgs <= cArgs`, but did not reject a nonzero argument count paired with a NULL `rgvarg` pointer. The subsequent native dereference would be caught by the panic boundary and reported as generic E_FAIL, obscuring malformed caller input.
- Added an explicit validation before slicing/dereferencing: nonzero `ArgCount` requires non-NULL `Args`; malformed DISPPARAMS returns E_INVALIDARG and the handler is not entered. Zero-argument events remain valid with a NULL `Args`.
- Added Windows/amd64 regression `TestNativeAutomationEventSinkRejectsMissingArgumentStorage`.
- Commits: implementation `4746f07cd496bb2f47fa24c79a026e705e86eaa9`; regression `bf4b08d7eb2044a24e6e0db75dc37a52ce121bd6`.
- Validation is pending an actual Windows runner. No formatting, compile, test, race, or vet pass is claimed.

## 2026-12-07 continuation — EXCEPINFO for callback failures

- `IDispatch::Invoke` populates caller-provided `EXCEPINFO` when the Go event handler returns an error or panics. The HRESULT remains `E_FAIL`; `scode` carries the same HRESULT and `bstrDescription` carries the error/panic text as a newly allocated BSTR. The panic boundary now records the recovered panic rather than returning only a generic HRESULT.
- When native argument conversion fails, `Invoke` writes the offending `rgvarg` index to `puArgErr` before returning `DISP_E_TYPEMISMATCH`.
- The description BSTR is transferred to COM ownership; the caller is responsible for freeing it. The helper tolerates a NULL EXCEPINFO pointer and contains its own panic boundary so error reporting cannot escape the COM callback.
- Added regression coverage for both returned errors and recovered panics, including decoding the BSTR description and freeing it after assertion.
- Added a regression for `puArgErr` on an unsupported argument VARTYPE; the index is the native `rgvarg` index required by `IDispatch::Invoke`.
- Commits: EXCEPINFO implementation `0db556562b130c88d604eb4133c52c75bfa27856`; BSTR cleanup proc `281453b36334d08976c03a716cbc62ee3b868c08`; tests `0ca7591afff3481afb8c6c68ae1e65a38c6df666`; panic reporting correction `2d4fcf46496207e331f40673fcd3aae44778ef71`; `puArgErr` implementation `8701de12214382093e4b5707d5afc7944599e2b7`; regression `60774ca9a79dfc469c4de78f40f3f46390fa6bb4`.
- Validation remains pending a Windows/amd64 runner. The new native layout and SysAllocStringLen ownership path have not yet been compiled or executed on Windows.

- Validation remains pending a successful Windows/amd64 runner; no formatting, compile, or test pass is claimed.


## 2026-12-07 continuation — outgoing dispinterface name resolution

- Added `NewNativeAutomationEventSinkWithNameIDs`, which binds a caller-supplied outgoing interface IID and a copied name-to-DISPID table to the sink. The table can include event member names and parameter names; matching is case-insensitive.
- Implemented `IDispatch::GetIDsOfNames`: validates the requested IID_NULL, argument pointers and count; resolves every supplied OLECHAR name; returns `DISP_E_UNKNOWNNAME` for missing names and `E_INVALIDARG` for malformed calls.
- Existing constructors remain compatible and retain their empty name table. The new metadata constructor rejects a zero outgoing IID.
- Added a Windows/amd64 regression covering case-insensitive member/parameter name lookup and unknown-name HRESULT.
- Commits: name lookup `f697e49837b9a0fe1e9583f44321b1fa7d3e2e9c`; explicit IID validation `e089a538bfb0c0ccfb999b139660bc3e29703d30`; regression `2bb9138a7d722b68386e4038542d17509daefc4f`; explicit IID test correction `62dfff878ebf2a5e13b7e6c8d3a8ce4f74f02dde`.
- This is name resolution metadata only. Native `ITypeInfo` and `ITypeLib` objects, type descriptions, and typelib-driven automatic parameter binding are still not implemented.
- Validation has not yet run on Windows/amd64; no gofmt, compile, or test success is claimed.


## 2026-12-07 continuation — structured outgoing event metadata

- Added `NativeAutomationEventMember` to keep an outgoing event's name, member DISPID, and ordered parameter metadata together.
- Added `NewNativeAutomationEventSinkWithMetadata`. It validates non-empty and unique event names/member DISPIDs, and non-empty unique parameter names within each event. Parameter names are intentionally scoped to their owning member: COM dispinterfaces commonly reuse names such as `Cancel` across multiple events.
- Extended `GetIDsOfNames` to resolve the first name as an event member and subsequent names against that member's parameter list, matching IDispatch name lookup semantics.
- Added `NativeAutomationEventMember.Arguments` to verify the invoked member DISPID and map native arguments to the declared VBA parameter order, including optional defaults and ByRef direction metadata.
- Added Windows/amd64 tests for member-scoped parameter name resolution, duplicate event metadata rejection, and conversion to a VBA argument frame (including optional default and ByRef metadata).
- Commits: metadata `51b3b1674d49a120306c7038966c8fffa3e3dbe0`; member-scoped parameter lookup `805043ed823e8d40805a53910da9e49a5f723aee`; metadata lookup tests `a30d3c167f6c22bce4f5abc0dbc5d73b8261eac7`; argument-frame adapter `11e3313a879768ccc1a5b3a9fe7a4fbb9bc4609e`; argument-frame tests `0449714a1feadbae4af4565e003dab5567244e8d`; test API correction `8405d68205ea78823b7c60bd1cb5718c158110cb`.
- This remains caller-supplied dispatch metadata, not a native `ITypeInfo` implementation or automatic type-library importer. The COM handler still receives the raw call; the host/runtime event bridge calls `member.Arguments(call)` to build its VBA frame.
- Windows/amd64 CI has not yet been observed for this batch; compilation and tests are not claimed as passing.

- Follow-up hardening: event metadata snapshots now clone optional default Variants and reject duplicate parameter DISPIDs within one event, preventing caller mutation and ambiguous named-argument identity (`8244d3a73584f0507fdc542cdd488d8ac80a4ba7`).


## 2026-12-07 continuation — native COM source adapter for WithEvents

- Added Windows/amd64 `NativeAutomationEventSource`, implementing the runtime's existing `AutomationEventSource` contract over a caller-owned `IDispatch` source reference, an owning `NativeAutomationSTA`, an outgoing dispinterface IID, and caller/type-library supplied event metadata.
- `SubscribeAutomationEvent` now performs FindConnectionPoint → create metadata-aware native IDispatch sink → Advise. The sink filters the subscribed event DISPID, maps the native call through `NativeAutomationEventMember.Arguments`, and invokes the interpreter callback synchronously so ByRef writes finish before COM Invoke returns.
- Unsubscribe performs Unadvise → release connection point → release sink on the source STA. It is idempotent and retryable. Because the existing cross-platform event contract exposes a no-error `func()`, a native cleanup failure panics at this adapter boundary; the interpreter's existing WithEvents cleanup wrapper captures that panic and retains the callback for retry.
- Added `NativeAutomationEventSourceCleanupError` with `RetryCleanup` for partial setup failures (including Advise returning a cleanup cookie) so failed native ownership cleanup is not silently discarded.
- Source metadata is snapshotted, including cloned optional defaults, and validates event/parameter names and DISPIDs before subscriptions begin.
- Added dispatch adapter regressions for argument-frame construction, optional Missing values, and ignoring unrelated DISPIDs.
- Commits: adapter `43314e09740ecdd1007120a53a03436939bd1f94`; partial Advise cleanup `00b416572f351cf452ef5c196e9a7474e3e052ec`; dispatch tests `517382b9fa1f0d932c454368a182db48ad8ef5c1`; metadata/cleanup hardening `389b1ba855b3c3aab7c1f4d773ffdd3847e86a2f`; pre-subscription cleanup retention `50236b1900ead7e881aef559084f2f795a7cac98`.
- The adapter currently targets STA-owned sources. MTA support, typelib-to-`NativeAutomationEventMember` conversion, and automatic discovery/selection among multiple outgoing source interfaces remain follow-up work.
- Windows/amd64 CI has not yet been observed for these commits; no formatting, compilation, or test pass is claimed.


## 2026-12-07 continuation — TypeLib-driven source interface discovery

- Added Windows/amd64 `ResolveNativeAutomationEventInterfaces`. It consumes the portable `typelib.Library` and `typelib.Provider`, resolves the CoClass source-interface relationships (including referenced libraries and aliases), walks inherited interface members, and projects dispatchable methods into `NativeAutomationEventMember` metadata.
- Added GUID parsing from canonical COM textual GUID form into `NativeAutomationInterfaceID`, preserving Windows GUID field byte order.
- Parameter projection preserves declared order, names, type strings, direction, optional flags, and supported default values. Parameter DISPIDs use their positional indices, consistent with the current native event-sink name lookup contract.
- Hidden/restricted methods and non-method members are excluded. Missing event DISPIDs, malformed source IIDs, unsupported default value types, and CoClasses without source interfaces return explicit errors.
- Added Windows/amd64 tests for GUID parsing, CoClass source interface discovery, member/parameter metadata projection, and missing-source rejection.
- Fixed a re-entrancy defect in the first native event-source adapter: STA helper methods already marshal through `Do`, so wrapping them in another `Do` would synchronously wait on the same STA queue. Subscription and cleanup now call the marshaling helpers sequentially without nested STA dispatch.
- Commits: TypeLib resolver `d47646c989353c62b9a07cfc0ffe6936ffe67602`; nested-STA fix `0ec774b714e191d6fc3fb6bb3c505d70a2c17ec4`; resolver tests `300ba8575770246bcce291fa90b45a52542b3860`.
- The resolver returns metadata for all source interfaces; callers still create one `NativeAutomationEventSource` per source IID and explicitly choose which event members to subscribe. Native ITypeInfo objects and registry-backed type-library loading remain the provider's responsibility.
- Windows/amd64 CI has not yet been observed for this batch; formatting, compilation, and test success are not claimed.


## 2026-12-07 continuation — unified multi-interface event source

- Added `NativeAutomationEventSources`, an aggregate adapter implementing the interpreter's existing `AutomationEventSource` interface over all source interfaces discovered for a CoClass.
- Unique event names are routed to their declaring outgoing interface automatically. If multiple source interfaces declare the same event name, implicit routing returns an explicit ambiguity error; callers can select the interface with `SubscribeAutomationEventFromInterface`.
- Construction is metadata-only and lazy: it creates no ConnectionPoint subscription until the interpreter actually binds an event handler. The caller continues to own the STA and source IDispatch reference.
- Added tests for unique event routing, ambiguous event rejection, and unknown event names.
- Commits: aggregate adapter `703f043fded74848f9d26f1b7411530b132b1f88`; API cleanup `9cae0bb92fb1607ef7f926fda978cf04c45a20c9`; routing tests `39acb145375619ffae97f4d537ddabe4f06b673b`.
- The aggregate currently rejects implicit subscriptions for duplicate event names rather than guessing an interface. The existing interpreter event contract does not carry a source-interface qualifier, so explicit routing is available on the native aggregate API but not yet expressible through plain `WithEvents` binding.
- Windows/amd64 CI and local compilation have not been verified for this batch.


## 2026-12-07 continuation — multi-interface routing and default-value hardening

- Added a unified `NativeAutomationEventSources` adapter over every source interface of a CoClass. Unique event names route to their owning interface; duplicate names are rejected as ambiguous unless the caller explicitly selects the interface.
- The aggregate is lazy: creating it allocates only Go metadata wrappers and does not advise COM connection points until an event handler is subscribed.
- Hardened TypeLib default-value projection: `float32` now remains VBA Single instead of widening to Double; native `int` and unsigned integer inputs are range-checked before narrowing to VBA Integer/Long.
- Added tests for multiple source interface routing, ambiguous names, unknown events, and default conversion range handling.
- Commits: multi-interface adapter `703f043fded74848f9d26f1b7411530b132b1f88`; routing tests `39acb145375619ffae97f4d537ddabe4f06b673b`; default conversion hardening `a3e2a5acb9ff52afa6ed5cfc72c94caaddf070c2`; conversion tests `aa28aa835b254ba4987aaeb1aac7294046245387`; final log update follows.
- The plain interpreter `AutomationEventSource` contract does not identify a source-interface name. Therefore duplicate event names cannot be selected automatically through ordinary `WithEvents`; native callers can use the explicit interface-selection method until the interpreter contract is extended compatibly.
- Windows/amd64 CI remains unverified for this batch.


## CI status for the multi-interface batch

- GitHub Actions run `47818581393` was created for commit `bbe0b5b741ebc7651557f2a6201048ec772229f2`. Both Linux and Windows jobs reported failure within seconds, before any step summaries were exposed.
- A retry of the failed jobs produced the same immediate failure. The GitHub job-log endpoint returned no downloadable log content and the workflow uploaded no diagnostic artifacts, so the cause cannot be attributed to source compilation, formatting, tests, or runner infrastructure from the available evidence.
- Treat this batch as committed but not CI-verified. Do not interpret the failed run as proof that the implementation compiles, and do not infer a source-code defect without the missing runner diagnostics.


## 2026-12-07 continuation — default outgoing interface selection

- Extended `typelib.CoClassInterfaceSet` with `DefaultSources`, preserving the COM `IMPLTYPEFLAG_FDEFAULT | IMPLTYPEFLAG_FSOURCE` relationship instead of discarding the default-source bit during CoClass resolution.
- `NativeAutomationEventInterfaceMetadata` now carries `DefaultSource`. The TypeLib adapter projects this flag by resolved type identity, including source interfaces reached through aliases and referenced libraries.
- The aggregate `NativeAutomationEventSources` now resolves duplicate event names to the sole default source interface. If no default source exists, or multiple default source interfaces declare the same event, the name remains ambiguous and callers must use explicit interface selection.
- This makes ordinary interpreter `WithEvents` binding compatible with the common COM CoClass case where one outgoing interface is marked default, without changing the existing `AutomationEventSource` contract.
- Added tests for preserving default source identity in the portable TypeLib resolver, projecting the flag to native metadata, selecting the default interface for duplicate names, and retaining ambiguity when no default exists.
- Commits: preserve default source flags `85940b4871989681baafdfd6e116a8d22ef36eec`; TypeLib projection `d6e79da1df4dde237d10c324df07a65b1a9c3da2`; aggregate routing `617d54044f53308b02e6a2c14f22908cbb1ad0ae`; aggregate tests `572203c304d1a5117f86f15c3cf1c5035acfe12f`; TypeLib tests `60bb8a60d44d6911189dce963e7470368435f422`; Windows metadata test `64d303aa273f4d239243e61f5f0c5b4ecc9a7305`.
- This selection follows COM's explicit default-source flag; it does not infer a default from declaration order.
- CI has not yet been checked for this commit batch.


## 2026-12-07 continuation — event argument ABI projection

- Corrected TypeLib-to-Invoke metadata projection to exclude `[lcid]` and `[retval]` parameters. These describe the native Automation ABI but are not entries in the script-visible `DISPPARAMS` argument list.
- Event parameter DISPIDs are now assigned from the filtered, script-visible argument order, keeping `GetIDsOfNames`, named arguments, and `DISPPARAMS` mapping aligned.
- Expanded the resolver fixture with both hidden parameter forms and verified only the two visible event arguments are exposed.
- Commits: exclude ABI-only parameters `ff8e41d622e2c2e70d3ef56d42f6895813839f95`; regression fixture `56a998f5e82db0a645de484f701ea9336b727074`.
- This is a metadata projection fix only; native ITypeInfo invocation and platform execution still require Windows CI validation.

- Added a final guard test proving that two outgoing interfaces both marked as default do not silently select one; such metadata remains ambiguous. Commit: `87014e9ea2921d67ca72572062025260f8595271`.
