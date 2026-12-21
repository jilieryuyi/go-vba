# Windows Automation unsafe.Pointer diagnostic inventory

## Evidence

- Source run: [Actions run #26538](https://github.com/jilieryuyi/go-vba/actions/runs/50701340048), Windows native Automation job.
- Commit under test: `bf4c0238c3e673b5947cb2bbef21336c3207bb32`.
- Extracted diagnostics: 417 `possible misuse of unsafe.Pointer` reports.
- Production files: 155 reports across 11 files.
- Test files: 262 reports across 17 files.
- This is a diagnostic inventory, not a claim that every conversion is unsafe. Each site needs semantic classification before changing representation.

## Production diagnostic distribution

| File | Reports | Subsystem |
|---|---:|---|
| automation_bstr_windows.go | 1 | BSTR |
| automation_byref_windows.go | 26 | BYREF storage and value references |
| automation_connection_point_windows.go | 6 | Connection points |
| automation_dispatch_reference_windows.go | 1 | Dispatch reference |
| automation_dispatch_windows.go | 1 | Dispatch |
| automation_event_sink_windows.go | 56 | Event sink and callbacks |
| automation_interface_reference_windows.go | 6 | Interface reference |
| automation_invoke_windows.go | 3 | Invoke argument/result ABI |
| automation_marshaled_interface_windows.go | 2 | COM marshaling stream |
| automation_typelib_native_windows.go | 52 | Type library native structures |
| automation_unknown_reference_windows.go | 1 | IUnknown reference |

## Test diagnostic distribution

| File | Reports | Subsystem |
|---|---:|---|
| automation_byref_windows_test.go | 42 | BYREF |
| automation_connection_point_windows_test.go | 15 | Connection points |
| automation_dispatch_fixture_windows_test.go | 27 | Dispatch fixtures |
| automation_dispatch_windows_direction_order_test.go | 1 | Dispatch ordering |
| automation_dispatch_windows_test.go | 22 | Dispatch |
| automation_event_sink_windows_test.go | 19 | Event sink |
| automation_event_sources_windows_test.go | 6 | Event sources |
| automation_invoke_safearray_bounds_windows_test.go | 20 | Invoke/SAFEARRAY bounds |
| automation_invoke_windows_test.go | 38 | Invoke |
| automation_marshaled_interface_windows_test.go | 6 | Marshaling |
| automation_native_reference_release_retry_windows_test.go | 1 | Reference release |
| automation_safearray_copy_lifetime_windows_test.go | 4 | SAFEARRAY copy lifetime |
| automation_safearray_decode_lease_windows_test.go | 5 | SAFEARRAY decode lease |
| automation_safearray_nested_lifetime_windows_test.go | 4 | SAFEARRAY nested lifetime |
| automation_safearray_partial_decode_cleanup_windows_test.go | 9 | SAFEARRAY partial cleanup |
| automation_safearray_reentrant_close_windows_test.go | 4 | SAFEARRAY reentrant close |
| automation_safearray_windows_test.go | 39 | SAFEARRAY |

## Classification and remediation rules

For every production site, record one of: Go-owned allocation (keep a typed pointer alive), COM-owned allocation (retain ownership and use the API-defined pointer type), borrowed ABI pointer (limit lifetime to the synchronous call and keep the owner alive), or integer/opaque handle (do not convert it to a Go pointer). For test sites, distinguish real Go backing memory from deliberately fabricated sentinel addresses; never dereference a sentinel, and prefer addressable Go storage when a test does not specifically need an opaque token.

Do not silence the `unsafeptr` analyzer, blanket-suppress files, or alter COM ABI layout to satisfy Vet. Changes must preserve ownership transfer, reference counting, callback reentrancy, retry cleanup, and native layout.

## Progress

- Diagnostic extraction and per-file subsystem inventory: complete.
- Per-site ownership classification: pending.
- Remediation: pending.
- CI validation: pending; run #26545 was queued at the last check and is not a pass.

## SAFEARRAY subsystem audit checkpoint (2026-12-21)

- Reviewed `internal/runtime/automation_safearray_windows.go` end-to-end: descriptor creation and scope registration, nested-array ownership transfer, per-element temporary VARIANT registration/clear, read pins, deferred destruction, cleanup retry, and bounds/index conversion.
- The SAFEARRAY production implementation itself does not appear in the 417-site `unsafeptr` diagnostic list. This is important: do not rewrite the production ABI conversions in this file merely to reduce the count.
- SAFEARRAY-related diagnostics are test-only: 65 reports across the existing six SAFEARRAY-focused test files (39 in `automation_safearray_windows_test.go`, and 4/5/4/9/4 in the existing copy-lifetime, decode-lease, nested-lifetime, partial-cleanup, and reentrant-close tests). These sites mostly exercise uintptr-based native callback seams and fake COM/native addresses; each needs to be distinguished from actual Go pointer lifetime violations.
- Existing coverage already exercises dimension order and HRESULT errors, invalid/inverted bounds, element count and row-major indexing, temporary VARIANT cleanup retry, nested SAFEARRAY copy lifetime, read leases, partial decode rollback, reentrant close, and deferred destroy retry. No redundant test file was added.
- No source-code change is justified by this audit alone. The next SAFEARRAY action is to classify the 65 test sites and determine whether the test seams can be made typed without changing the production ABI or weakening the fake-native boundary.
- A2 remains in progress until test-site classification and the Windows CI run are complete.

## BYREF native allocation ownership correction (2026-12-21)

- Reviewed `automation_byref_windows.go` around allocation, scalar/DECIMAL/VARIANT reads and writes, [out] initialization, cleanup, and retryable close.
- Confirmed `NativeAutomationByRefArgument.pointer` is the raw address returned by Windows `CoTaskMemAlloc`, not a Go heap pointer. The old implementation repeatedly converted this stored uintptr back into Go pointers for byte-slice and VARIANT access.
- Added a typed `storage unsafe.Pointer` view at the allocation boundary and routed all Go-side access to the CoTaskMem block through that typed field. Kept the raw uintptr separately for Win32 ABI calls and the existing public `Pointer() uintptr` contract. The typed view is cleared when the native allocation is freed.
- Changed the native DECIMAL codec helpers to accept `unsafe.Pointer`, updated the VARIANT writer and the existing ByRef decimal test in place. No new test file was created.
- Commits: `f05cc90837459628c055984db54beeb66f49b380` (typed storage owner), `a193676e1993696033af8246dd7dc98874a846d7` (typed DECIMAL caller), `02c9573f6b101284d09d50c5c9178c19bcce1425` (test), `99dbc252a686f890fe257f5107a9d38fd20ace56` (initialize through typed view).
- Static follow-up: the 26 source diagnostic lines in this file now use the typed owner for the allocation-backed memory accesses; one intentional conversion remains at the `CoTaskMemAlloc` boundary, where a Windows-native allocation address is first represented as `unsafe.Pointer`. The remaining conversion must be checked against the actual Windows Vet output before claiming the diagnostic is resolved.
- Validation: GitHub Actions run #26558 (run ID `50702776574`) is queued for both Go 1.23 Linux tests and Windows native Automation. No test or Vet pass is claimed until those jobs execute.
- A3 remains in progress: ByRef ownership correction is committed, but the 42 ByRef test diagnostics and remaining Variant/marshalling sites still need semantic classification and CI validation.

## BYREF test fixture pointer cleanup (2026-12-21)

- Updated the existing `automation_byref_windows_test.go`; no additional test file was created.
- Replaced 27 direct `unsafe.Pointer(argument.Pointer())` conversions with the internal typed `argument.storage` owner. Replaced two additional conversions where a local `cellPointer` had been copied from the same `Pointer()` result.
- Changed the scalar round-trip fixture writer callbacks from `func(uintptr, any)` to `func(unsafe.Pointer, any)`, and passed the typed BYREF storage directly. This removes the test's uintptr-to-pointer round trip without changing the production native-call ABI.
- Commits: `f5f34df823784e4d02ea4ee338ba0bdc82f493e9` and `b9c1eb9830c029b5352c6389ca2247da3cd0c699`.
- Remaining test diagnostics include deliberate fake COM object/vtable pointers and callback seams whose signatures mirror native uintptr arguments. They are not mechanically rewritten: future changes must keep Go pointer owners typed and alive while preserving the exact native boundary.
- CI: Runs #26558 (`50702776574`) and #26559 (`50702862406`) both remain queued for Windows native Automation and Linux tests. No test/Vet result is available; no pass is claimed.

## VARIANT argument ownership review (2026-12-21)

- Reviewed `automation_variant_windows.go` for the single-argument VARIANT owner and contiguous rgvarg buffer.
- Both owners keep the Go backing allocation strongly reachable in their owning structs; native `VariantClear` is invoked while the owner remains live, and cleanup uses `runtime.KeepAlive` after the native callback. Buffer elements are cleared in reverse order and per-element completion state is retained across failures for retry.
- `Pointer()` exposes an address only for the documented synchronous native call; it does not transfer ownership of the Go allocation. The callers must continue to retain the owner through the full Invoke call. No code change made because the current ownership/cleanup design is internally consistent; converting these owners to uintptr-backed storage would make lifetime guarantees weaker.
- The DECIMAL helper now receives a typed pointer from the VARIANT layout.
- A3 continues: review only; Windows vet/test execution is still blocked behind queued runners, so no validation pass is claimed.

## Dispatch/Invoke typed-pointer boundary cleanup (2026-12-21)

- Reviewed `automation_invoke_windows.go`: the IDispatch vtable and Invoke entry are opaque native ABI addresses; the native call is synchronous and the call frame, result VARIANT, EXCEPINFO, argument-error slot, parameter owner, and scope are explicitly kept alive across the call. Those ABI-facing uintptr values remain unchanged.
- Removed an unnecessary uintptr round trip when decoding VT_DECIMAL: `readNativeAutomationDecimal` now receives the typed VARIANT layout pointer directly.
- Changed the deferred EXCEPINFO fill seam to accept the EXCEPINFO address as `unsafe.Pointer`; conversion to uintptr occurs only at the immediate `syscall.SyscallN` ABI call. The production callback no longer converts a stored uintptr back to a Go pointer.
- Updated the four existing deferred-fill tests in `automation_invoke_windows_test.go` to use the typed pointer callback signature and dereference it directly. No new test file was added.
- Commits: `7e5aafed6b67156a61e96bf215219f025d1059ea` and `8f56ffa464a6b4b21f1219730d5cb9bd7d829d3b`.
- Remaining Invoke findings include COM-owned BSTR addresses returned in native VARIANT/EXCEPINFO fields and opaque native vtable/function pointers. These require a dedicated typed-layout/ABI review; they are not blindly rewritten.
- Validation remains pending because the Windows/Linux Actions runners inspected in this continuation were queued. No test or vet pass is claimed.

## COM BSTR typed ownership in Invoke decoding (2026-12-21)

- Changed the three BSTR members in `nativeEXCEPINFOLayout` from `uintptr` to `unsafe.Pointer`. Their pointer-sized representation and offsets remain ABI-compatible; the existing Windows test continues to assert EXCEPINFO size 64 and `bstrSource` offset 8.
- Changed `copyNativeBSTR` to accept a typed `unsafe.Pointer`, check nil, and read UTF-16 units directly from that pointer. Conversion to uintptr occurs only at the immediate `SysStringLen` syscall boundary.
- VT_BSTR decoding now reads the union slot as a typed pointer instead of decoding it into uintptr and converting it back.
- EXCEPINFO cleanup iterates typed pointer fields and converts to uintptr only at the immediate `SysFreeString` ABI boundary. Successful frees clear fields to nil; failed frees retain the typed pointer for scope retry.
- Updated the existing `automation_invoke_windows_test.go` BSTR and cleanup tests; no new test file was created. Cleanup sentinel addresses now point to live test storage instead of fabricated integer addresses.
- Commits: `56ca29dd7f92b128956bbe151c916c302ea9b842`, `56aac03a851ea9ad21ae14c85fbff21deaf8e829`, `325d6a52f3566d7fbdc4c33b368fcf84f446d6dd`, `976479c9f457a550d1f08be34c155927db28130e`, `5709ce7a8677afd3ffa88243df905fdd44b6f405`.
- The EXCEPINFO layout remains 64 bytes on Windows/amd64; validation must be confirmed by the Windows runner. Existing runs #26558 and #26559 remain queued at the latest inspection; no test/vet pass is claimed.

## Event Sink native allocation ownership (2026-12-21)

- Reviewed the IDispatch event sink registry, QueryInterface/AddRef/Release critical sections, callback pinning, and final-release path. COM `this` and vtable addresses remain opaque uintptr identities at the ABI boundary; they are not Go heap pointers.
- Changed the two `VirtualAlloc` allocations (the COM object cell and its vtable) to be retained as typed `unsafe.Pointer` owners in `nativeAutomationEventSinkState`. The uintptr values remain only for COM identity/map lookup and native ABI calls.
- Go-side vtable initialization now uses the typed allocation pointer directly. The object cell is initialized through its typed pointer. Final Release frees the typed owners, rather than converting stored uintptr addresses back to pointers.
- Updated the existing `automation_event_sink_windows_test.go` reference-count test to assert that typed owners are retained and match the published COM addresses. No new test file was added.
- Commit: `b011689836fb18a257fe07f882895a8592053aae`; test commit: `ed34e0c405aff2284b3f45cf287650b8093089bb`.
- Connection Point review: the returned IConnectionPoint pointer is a separately owned COM reference; the container reference is closed after lookup, active subscriptions prevent connection-point Close, and Unadvise only discharges the cookie/reference edge after successful HRESULT. The vtable/function addresses remain native ABI values.
- Marshaled-interface review: the IStream marshal packet remains a COM-owned interface pointer; CoGetInterfaceAndReleaseStream consumes it on unmarshal, while abandoned leases use CoReleaseMarshalData before releasing the stream. Retry flags preserve incomplete cleanup. No unsafe layout change was made without evidence of a Go-owned pointer round trip.
- Windows execution is still required to validate the changed build and native lifecycle tests; no pass is claimed.

## Event callback borrowed ByRef pointer lifetime (2026-12-21)

- Changed `nativeAutomationEventByRefReference.pointer` from uintptr to `unsafe.Pointer`. These addresses are borrowed caller-owned VARIANT/ByRef storage and remain valid only for the synchronous Invoke callback; retaining them as uintptr discarded Go pointer liveness information.
- Changed the VARIANT union helper and event argument snapshot helpers to accept typed pointers. The Invoke argument walk now converts the ABI `rgvarg` base once and uses `unsafe.Add` for typed per-argument addresses.
- ByRef reads/writes, DECIMAL helpers, VariantClear, and SysReAllocStringLen now operate on the typed pointer; uintptr conversion remains only at immediate native ABI calls and for the existing public identity value.
- Updated existing ByRef tests to pass typed pointers directly, including aliased target synchronization coverage. No new test file was added.
- Commits: `99aa26880b1fb089cedbd51f0d3d5c6f8bb6239f`, `130b938a94d744a8fd646ef9eb32db46a89b3714`, `128d113cd5678c9aed77234417fbf8ad2268e2a5`, `9d4a5d19f8bd97e1b9b3d5616a65581e2cc72e89`.
- Windows native execution is pending; no Vet/test pass is claimed.

## Event Sink EXCEPINFO BSTR typed fields (2026-12-21)

- Changed `nativeEventEXCEPINFO.Source`, `Description`, and `HelpFile` from uintptr to `unsafe.Pointer`, matching the COM EXCEPINFO pointer fields and keeping the BSTR pointers typed while owned by the caller's EXCEPINFO.
- BSTR allocation and release seams retain their uintptr ABI signatures; conversion occurs at the allocation-result or immediate OleAut32 call boundary. Allocation rollback still tracks each allocated BSTR and clears the EXCEPINFO on failure.
- Updated the existing event-sink tests to read/free typed BSTR fields, and added Windows/amd64 EXCEPINFO size/offset assertions (64 bytes; Source 8, Description 16, HelpFile 24). No new test file was added.
- Commits: `8482d868bd3b1fc97206e42a0b4a349cc3180945`, `6619e366af5895a24e071bc9d15e0566b3fa7e0c`, `6c3e960c8aaa98373ea26f4ea6121ee2fe4f90ee`, `8927822a7014530e5c1b7701ee23c57856288823`, `5e3b35acc484614729844e8335dfe3ea6faf2170`.
- Actions runs #26588–#26592 were queued at the latest inspection; no Windows or Linux validation pass is claimed.

## Event Sink BSTR snapshots and GetIDsOfNames pointer walk (2026-12-21)

- The ByRef BSTR reader and ordinary VARIANTARG BSTR snapshot now load the BSTR slot as `unsafe.Pointer`, read UTF-16 units directly from that typed pointer, and convert only for the immediate `SysStringLen` call.
- `IDispatch::GetIDsOfNames` now views the incoming name-pointer array as `[]unsafe.Pointer` and advances each UTF-16 name with `unsafe.Add`; removed uintptr pointer arithmetic and the uintptr-to-pointer round trip for each character.
- Updated existing Event Sink test call sites to pass typed pointers to the ByRef argument snapshot and DECIMAL helpers after their signatures changed. No new test file was created.
- Commits: `6f10617f987fc176108076363b24a6609b3627d2`, `e2247620350a665b37deb1f16669231e0c177330`, `0588955e199130464a66a25bee702ac0a18f1865`.
- Latest Actions run #26597 is queued; Windows compilation, native tests, and Vet remain unverified.

## Event Sink name-pointer fixtures and typed-helper call-site audit (2026-12-21)

- Existing GetIDsOfNames tests now keep their UTF-16 name pointers in `[]unsafe.Pointer` rather than integer arrays, so the Go collector can see the pointed-to name buffers while the native callback reads the ABI-compatible pointer array.
- Updated the partial unknown-name test fixture in the same existing test file.
- Audited changed Event Sink helper call sites across production and tests: `copyNativeAutomationEventArgument`, `copyNativeAutomationEventByRefArgument`, `readNativeAutomationDecimal`, and `writeNativeAutomationDecimal` now receive typed pointers consistently; stale uintptr call sites were corrected.
- Commits: `83880410b38c2c7a6b3a16a7760b834ccc9b226b`, `6bd31bed295a1456e3d22d5ad4d9fbf9ef954a96`.
- Latest observed Windows native Automation and Go Test jobs are still queued; source compilation and execution remain unverified.

## BYREF test fake COM object lifetime cleanup (2026-12-21)

- In the existing `automation_byref_windows_test.go`, replaced synthetic COM objects represented as uintptr arrays with a typed test object whose vtable field is `unsafe.Pointer`. The fixture constructor returns the native ABI address separately while the typed owner remains live through deferred `runtime.KeepAlive`.
- Updated both mixed IDispatch/IUnknown fixture groups and the individual nested dispatch/unknown retry fixtures. The intentionally invalid null-vtable object cases now also retain a typed pointer owner through the test.
- No new test file was created. Remaining uintptr arguments in the SAFEARRAY/COM seams are native ABI inputs/outputs and still require per-seam classification; this is not a claim that all ByRef test diagnostics are resolved.
- Commits: `789db9aadd8a027acd66f0a6b49e39fa590227c0`, `6118a339b529e527846caa18b74341a9fa2a061e`.
- Actions runs #26604 and #26605 are queued; Windows execution and Vet validation remain pending.

## SAFEARRAY test fake COM fixture ownership cleanup (2026-12-21)

- Added a shared helper to the existing `automation_safearray_windows_test.go` test module that builds a fake COM object with a typed `unsafe.Pointer` vtable field and registers a test cleanup KeepAlive root.
- Reused the helper from the existing SAFEARRAY copy-lifetime and partial-decode-cleanup test files. Removed the uintptr-backed object/vtable fixture arrays in all three locations.
- No new test files were created. SAFEARRAY output pointers, element pointers, and fake native callback seams remain separate ABI-boundary audit items; the original 65 SAFEARRAY test diagnostic inventory is not yet marked resolved.
- Commits: `710b58d0e157a03aec9bc6af2abaad7051bca385`, `81fd42e152948d9078e90984107590c91f16813a`, `b06b8f6347cf1ba0e44285be3b14ac1d7ed1ccbc`.
- Actions runs #26608–#26610 are queued; no Windows test/Vet result is available.

## SAFEARRAY callback seams retain typed output and element pointers (2026-12-21)

- Changed the SAFEARRAY test seams for GetLBound/GetUBound, GetElement/PutElement, and Create so Go-side callback parameters for bounds, indices, VARIANT storage, and SAFEARRAYBOUND storage are `unsafe.Pointer`; only the real `syscall.SyscallN`/LazyProc boundary converts them to uintptr.
- Updated all six existing SAFEARRAY test files to use the typed callback signatures and directly dereference typed pointers. The production implementation now passes typed bounds/index/value pointers to those seams and does not round-trip them through uintptr.
- SAFEARRAY handle identity and dimension/VARTYPE scalar arguments remain uintptr because they are opaque COM handles or ABI scalars, not Go memory owners. The independent VariantClear ABI seam still uses uintptr and remains part of the broader shared Automation callback audit.
- No test files were added or split. The prior 65-diagnostic SAFEARRAY test inventory is not marked complete until the Windows Vet run reports the new baseline and remaining sites are reconciled.
- Commits: `03fb032cef8e84d78389f35fa6c051d0097a8c43`, `d50f7549e02b16ed9b8f966aeea6ee8b4bfa20a0`, `567cbc9f7222ce13971bb73c5b2fac1162b80aee`, `fb450accac7a9a9a532d8398419bfed3c7de32c4`, `f624ea60d1a1741df046c7efc7708f9ee225c6a7`, `4beed4b41f35a133c21c807971f35c0ba16dcd08`, `79b3f9af55d62441eb1704d519f88b3c2cf0c87d`, `0c94396957c5f2cdce795c0832bc608a8567e4a2`, `c4452dc60252a90e7638ce29c21b487980bdeabd`, `ea5018d0a6209fafdf63085060c9856a3d5dcce9`, `e1d5e803c933bc1edd73b6846af426c00cfdad93`.
- Latest Actions run #26623 is queued; no Windows compile, test, or Vet result is available.


## SAFEARRAY typed callback re-inspection (2026-12-21)

- Re-inspected the six existing SAFEARRAY Windows test modules after commits through `d932c7ff045999b030398cd58951349d79a23c33`.
- Confirmed the current SAFEARRAY production callback seams carry bounds, indices, element values, and creation bounds as `unsafe.Pointer`; the native syscall boundary converts them to uintptr immediately. Test callbacks use typed parameters for these Go-memory addresses.
- Confirmed the shared fake COM helper stores its vtable as `unsafe.Pointer` and registers a test cleanup KeepAlive root. SAFEARRAY descriptor handles and deliberately fabricated test handles remain opaque uintptr identities and must not be converted to Go pointers or dereferenced.
- Remaining concrete follow-up: `variantClearCall` is still a shared `func(uintptr) uintptr` seam. SAFEARRAY tests that inspect temporary VARIANT storage convert this callback argument back to `unsafe.Pointer`. Audit all consumers before changing the shared seam; a dedicated typed SAFEARRAY cleanup seam may be lower-risk, but it must preserve the immediate OleAut32 ABI conversion and retry semantics.
- The prior 65 SAFEARRAY test diagnostics came from run #26538 before the recent typed callback and fake-COM fixture commits. They are a historical baseline, not a current count. No post-change Windows Vet output exists because latest run #26625 is queued with empty job steps.
- Status: pointer classification refined; no additional production change made because the remaining callback contract is shared and requires a consumer-wide compatibility review. A2 remains in progress; no validation pass is claimed.


## Shared VariantClear callback pointer migration (2026-12-21)

- Changed the shared `variantClearCall` callback signature to accept `unsafe.Pointer`. The production wrapper converts the typed pointer to uintptr only for the immediate `procVariantClear.Call` ABI invocation.
- Migrated production call sites in `automation_variant_windows.go`, `automation_safearray_windows.go`, `automation_event_sink_windows.go`, and `automation_byref_windows.go`. This removes the Go-memory uintptr round trip from VARIANT cleanup, SAFEARRAY temporary cleanup, Event Sink ByRef replacement, and ByRef VARIANT cell cleanup.
- Migrated existing callbacks in the VARIANT, SAFEARRAY, SAFEARRAY lease/lifetime, Invoke, Event Sink, ByRef scope lease, and Invoke SAFEARRAY bounds tests. Existing test files were reused; no new files created.
- Numeric pointer offsets retained in a few table tests are only for asserting contiguous VARIANT buffer slot order; they are not converted back to pointers or dereferenced.
- Actions runs #26628–#26641 are queued; no Windows compile/test/Vet or Linux suite result is available at this checkpoint.
- Status: typed callback migration committed; Windows diagnostics and runtime validation remain pending. No clean Vet result is claimed.


## Shared VariantClear typed-pointer migration — current main checkpoint (2026-12-21)

- Current main HEAD: `0ee6e4592ee6ab3f8c74d11874d7b86fffdaac55` (`docs: inventory VariantClear typed pointer migration`).
- The shared `variantClearCall` migration described above is now committed: its callback accepts `unsafe.Pointer`, and conversion to `uintptr` is confined to the immediate `LazyProc.Call` boundary. Production consumers in VARIANT, SAFEARRAY, Event Sink, and BYREF cleanup now pass typed storage pointers.
- Existing callbacks were migrated in their current module test files (VARIANT, SAFEARRAY and its lifetime/lease tests, Invoke, Event Sink, BYREF, and Invoke SAFEARRAY-bounds); no test files were added.
- The prior SAFEARRAY note about `variantClearCall` retaining a uintptr callback is superseded by this migration. The 65 SAFEARRAY test findings and 417 total findings remain historical counts from run #26538, not a current post-fix diagnostic count.
- Current Actions push run: [#26647](https://github.com/jilieryuyi/go-vba/actions/runs/50705747719), run ID `50705747719`, for this HEAD. Both `Test (Go 1.23)` and `Windows native Automation (Go 1.23)` are queued with no steps/results. This is pending, not a pass or failure.
- Next: obtain the first post-migration Windows Vet output, reconcile the new diagnostic baseline by file and site, then continue A2/A3/A4 based on actual remaining diagnostics. Do not mechanically rewrite opaque COM handles, vtable addresses, HREFTYPE tokens, or syscall ABI values. Keep tests consolidated in existing subsystem files.
- Status: shared callback contract migration implemented; A2/A3/A4 semantic audit and A5 validation remain open. Overall five-package audit remains 1/5 (20%); no percentage increase is claimed before Windows validation.


## Dispatch argument-buffer typed-owner follow-up (2026-12-21)

- A4 source review found one remaining Go-owned-memory round trip in `BuildNativeAutomationDispatchParameters`: the code recovered each ByRef VARIANT slot from the ABI-facing `DISPPARAMS.rgvarg uintptr` even though the owning `NativeAutomationVariantArgBuffer` was still directly available.
- Replaced that recovery with direct indexing of `buffer.layouts[i]`. The public/native `rgvarg` field remains uintptr for the COM ABI; only Go-side access now uses the typed owner. This does not alter layout, argument ordering, or ownership.
- Existing coverage in `automation_dispatch_windows_test.go` already checks contiguous rgvarg storage, VARTYPE ordering, ByRef cell population, and argument aliasing; no test file added.
- Commit: `fd72c01782c633a937644ffea98b02f9437fac04`.
- Remaining dispatch/event-sink uintptr values are being treated as ABI object/vtable/function addresses or callback arguments until each owner/lifetime relationship is proven; no blanket conversions are planned.
- Validation: current main push run #26648 remains queued (Linux and Windows jobs have not started). This source change is committed but not yet Windows-compiled or Vet-validated.
- A4 remains in progress; A5 remains pending. Do not claim the 417-site historical diagnostic baseline is resolved until a post-change Windows Vet log is available.


## Dispatch/Invoke ABI pointer classification follow-up (2026-12-21)

- Re-inspected remaining unsafe pointer operations in `automation_dispatch_reference_windows.go` and `automation_invoke_windows.go` after the dispatch argument-buffer typed-owner correction.
- `automation_dispatch_reference_windows.go` reads the vtable address from an owned native COM interface pointer. This is a foreign COM object/vtable address, not Go-managed storage; keep its ABI representation and do not reinterpret it as a Go heap pointer.
- `automation_invoke_windows.go` traverses the native IDispatch vtable and its Invoke function slot. These are native COM ABI addresses. IID, EXCEPINFO, and argument-error addresses are Go-owned call-frame values passed synchronously across the syscall boundary and remain rooted by the invoking frame; DECIMAL and BSTR data are accessed through typed pointers after the call boundary.
- No additional source edit was made because the reviewed conversions represent native ABI addresses or synchronously borrowed call-frame addresses, not the Go-owned uintptr round trip fixed in Dispatch argument construction. Avoid blanket conversion changes that would misclassify COM pointers.
- Latest main at audit time: `f7bba6ce2469aa864ec858b361faa6756c76a939`; run #26651 has both Linux and Windows jobs queued and no steps. No post-fix Windows Vet output or test result is available. Historical 417 diagnostics remain a pre-fix inventory only.
- Status: this classification increment is recorded; A4 callback review and A5 validation remain open.


## Event Sink final native allocation release retry (2026-12-21)

- Found a cleanup durability gap in `nativeEventReleaseCore`: it removed the COM identity from the registry before calling `VirtualFree`, then ignored both free errors. A failed native free therefore leaked the allocation and made the Go-owned `NativeAutomationEventSink.Close` report success with no retry owner.
- Final Release now changes the refcount to zero but retains the registry state until both vtable and object allocations are freed. Zero-ref entries cannot be resurrected by AddRef, QueryInterface, or callback-state acquisition.
- A per-state free mutex and independent `vtableFreed`/`objectFreed` flags serialize cleanup and make partial success retry-safe. The checked Go owner Release surfaces a VirtualFree error; a subsequent Close retries only the unfinished free. The COM ABI Release wrapper still returns zero on callback failure.
- Added an injectable native free seam and a regression in the existing `automation_event_sink_windows_test.go` that fails the first free, verifies the state remains registered and the first allocation is not freed twice, then retries Close successfully. No new test file.
- Commits: `4af1a283f73314424f444414ec06d8698bf621cb`, `773aea1f17dfd9a9f4c4c5a87c050e473770d05f`, `5a803e5b1bb574feea435358841b85b6ed64f206`.
- Validation: latest push run for test commit #26655 is queued; no Windows/Linux job execution or Vet result is available. This change is source-reviewed but not yet runtime-validated.
- Status: one concrete A4 cleanup defect fixed; A4 remains in progress and A5 remains pending.


## Event Sink zero-ref pointer visibility (2026-12-21)

- Follow-up review found that retaining registry state after a failed final `VirtualFree` is necessary for retry, but the wrapper's `Pointer()` previously still returned the raw address. In a partial-free state the vtable may already have been freed, so exposing that address could let callers attempt a call through invalid native memory.
- `Pointer()` now requires a live registry entry with non-zero COM refs; `SupportsOutgoingInterface` applies the same non-zero-ref condition. The internal `sink.pointer` and registry state remain intact so `Close()` can retry remaining frees, while public access reports the sink as unavailable.
- Extended the existing `TestNativeAutomationEventSinkFinalReleaseRetriesPartialVirtualFree` regression to assert pointer hiding and interface rejection during partial cleanup. No new test file.
- Commits: `9e4ee2b8ca0921793f2e0f566174fc244cb71e0d`, `ffd775f7b736f6ae755c4a521b37041531a53e8f`.
- Validation remains pending; Actions runners are queued, not passed.


## Event Sink Close-transition pointer visibility (2026-12-21)

- Re-inspection of wrapper state transitions found `Pointer()` and `SupportsOutgoingInterface()` rejected `closed` and zero-ref states but did not reject `closing`. `Close()` sets `closing=true` before draining pending releases and dropping the initial COM reference, so another goroutine could still obtain the borrowed raw address during teardown.
- Both accessors now reject the `closing` state. `AddRefPointer()` already rejected it, so all public routes for obtaining or advertising the COM pointer now agree.
- Added `TestNativeAutomationEventSinkHidesPointerWhileCloseIsInProgress` to the existing Event Sink test file. It verifies visibility before Close, hidden access during a reserved Close transition, and restoration after the reservation is rolled back. No new test file.
- Commits: `a70b2c609ff0dcba8a734c868f85d4f00993c727`, `20abd370f5188ae085e6de2285d821cbd03e9e69`.
- Validation: latest Actions jobs are queued; no test/Vet result is claimed.


## VT_BYREF IDispatch final cleanup retry seam (2026-12-21)

- Found an inconsistency in `NativeAutomationByRefArgument.Close`: final cleanup of a non-NULL `VT_DISPATCH*` cell called `releaseNativeAutomationDispatch` directly, bypassing the existing `releaseNativeAutomationByRefDispatchCall` seam. This meant deterministic injected Release failures were honored by Sync compensation and InitializeOutput, but not by Close. The existing regression `TestNativeAutomationByRefCloseRetriesDispatchRelease` already injects the first failure and checks that the native cell remains intact for a later retry.
- Changed Close to use the same seam. This preserves the cell pointer until Release succeeds and makes the existing retry regression exercise the real final cleanup path without adding a test file.
- Commit: `0b7c1ecfe7aabd6e543afeb27082e96e043c3bbb`.
- Validation: not yet executed; CI runs are queued.


## BYREF initial VARIANT construction cleanup ownership (2026-12-21)

- Found that `buildNativeAutomationByRefArgument` registered its native allocation with `AutomationResourceScope` only after initial payload marshalling. On a failed `writeNative`, it ignored `clearVariantCell` errors and unconditionally freed the CoTaskMem allocation. That could discard the only retry path if a partially initialized VARIANT owned native payload and VariantClear failed.
- Register the result owner immediately after allocation. If initial marshalling fails, attempt `result.Close()` and join its error with the marshal error. A failed cleanup leaves the callback in the scope, retaining the typed storage and retry path; the allocation is freed only after successful cleanup.
- Added `TestNativeAutomationByRefBuilderRetainsFailedInitialVariantClear` in the existing BYREF test file. It injects one VariantClear HRESULT failure during rejected initial VT_UI8 marshalling and verifies that scope.Close retries VariantClear.
- Commits: `bfd10f9b7cbdf50b190aa49de41a935ad9329eef`, `c52b142e0ea182cc5cb6fe7f955cc351c2280efd`.
- Validation: pending Actions; no pass claim.


## SAFEARRAY bound ordering before unsigned count (2026-12-21)

- Found that `nativeSafeArrayBounds` checked Windows LONG representability, then computed the inclusive element count with unsigned subtraction. Reversed extreme endpoints `MaxInt32..MinInt32` wrap modulo 2^64 to a small positive count and could pass the existing zero/oversize checks, despite representing an invalid bound.
- Added an explicit `Upper < Lower` rejection before unsigned arithmetic.
- Added `TestNativeSafeArrayBoundsRejectsReversedExtremeLongEndpoints` to the existing SAFEARRAY test file. Existing ordinary reversed-bound coverage remains.
- Commits: `dc1e774f88f2716fe13fbcd1cc02f4382ae148b9`, `f30ed7f35e5a1249d85d870a871c5b1e69a5bec4`.
- Validation: pending Actions; no pass claim.
